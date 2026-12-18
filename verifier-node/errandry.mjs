import { createHash, createPrivateKey, createPublicKey, sign, verify } from 'node:crypto'

class Refusal extends Error {}
function check(condition, reason = 'malformed') {
  if (!condition) throw new Refusal(reason)
}

const own = Object.hasOwn
const integer = Number.isSafeInteger
const natural = x => integer(x) && x >= 0
const string = x => typeof x === 'string'
const object = x => x !== null && typeof x === 'object' && !Array.isArray(x)
const sized = (x, max) => string(x) && x.length > 0 && Buffer.byteLength(x) <= max
const digest = x => string(x) && /^[A-Za-z0-9_-]{43}$/.test(x)
const identifier = x => string(x) && /^[A-Za-z0-9_-]{16,128}$/.test(x)
const name = x => string(x) && /^[a-z0-9_]{1,32}$/.test(x)
const unit = x => string(x) && /^[a-z0-9_]{1,16}$/.test(x)
const distinct = xs => new Set(xs).size === xs.length

function fields(x, required, optional = '') {
  const keys = required.split(' ')
  const allowed = new Set([...keys, ...optional.split(' ').filter(Boolean)])
  check(object(x) && keys.every(k => own(x, k)) && Object.keys(x).every(k => allowed.has(k)))
}

function list(xs, max, test) {
  check(Array.isArray(xs) && xs.length >= 1 && xs.length <= max && xs.every(test) && distinct(xs))
}

// JSON.stringify is used only for the escaping of a single string.
function write(x, depth) {
  if (string(x)) {
    check(x.isWellFormed() && Buffer.byteLength(x) <= 32768)
    return JSON.stringify(x)
  }
  if (integer(x) || typeof x === 'boolean') return String(x)
  check(depth <= 8)
  if (Array.isArray(x)) return '[' + x.map(v => write(v, depth + 1)).join(',') + ']'
  check(object(x))
  return '{' + Object.keys(x).sort().map(k => {
    check(/^[a-z0-9_]{1,64}$/.test(k))
    return '"' + k + '":' + write(x[k], depth + 1)
  }).join(',') + '}'
}

export function canonical(x) {
  check(object(x))
  const data = write(x, 1)
  check(Buffer.byteLength(data) <= 65536)
  return data
}

export const hash = x => createHash('sha256')
  .update(string(x) || x instanceof Uint8Array ? x : canonical(x)).digest('base64url')
// Call after parsing the compact JWS. Receipt links use hash(raw).
export const ref = jws => hash(jws.slice(0, jws.lastIndexOf('.')))
const encode = x => Buffer.from(canonical(x)).toString('base64url')

function decode(s, length) {
  check(string(s) && /^[A-Za-z0-9_-]+$/.test(s))
  const bytes = Buffer.from(s, 'base64url')
  check(bytes.length === length && bytes.toString('base64url') === s)
  return bytes
}

function parseJSON(part) {
  check(part.length <= 87382)
  const bytes = decode(part, Math.floor(part.length * 3 / 4))
  let value
  try {
    value = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes))
  } catch {
    throw new Refusal('malformed')
  }
  // Duplicate names cannot survive parsing, so byte equality also rejects duplicates.
  check(bytes.equals(Buffer.from(canonical(value))))
  return value
}

function publicKey(jwk) {
  fields(jwk, 'crv kty x y')
  check(jwk.kty === 'EC' && jwk.crv === 'P-256')
  decode(jwk.x, 32)
  decode(jwk.y, 32)
  try {
    // OpenSSL validates the affine point on import.
    return createPublicKey({ key: jwk, format: 'jwk' })
  } catch {
    throw new Refusal('malformed')
  }
}

export function thumbprint(jwk) {
  publicKey(jwk)
  return hash(jwk)
}

export function signJws(kind, payload, privateJwk) {
  const { crv, kty, x, y } = privateJwk
  const kid = thumbprint({ crv, kty, x, y })
  const key = createPrivateKey({ key: privateJwk, format: 'jwk' })
  const input = encode({ alg: 'ES256', typ: 'errandry-' + kind + '+jws', kid }) + '.' + encode(payload)
  const sig = sign('sha256', Buffer.from(input), { key, dsaEncoding: 'ieee-p1363' })
  return input + '.' + sig.toString('base64url')
}

const order = BigInt('0xffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551')

export function parseJws(raw, kind) {
  check(string(raw) && raw.length <= 174852)
  const parts = raw.split('.')
  check(parts.length === 3)
  const header = parseJSON(parts[0])
  fields(header, 'alg kid typ')
  check(header.alg === 'ES256' && digest(header.kid) && header.typ === 'errandry-' + kind + '+jws')
  const body = parseJSON(parts[1])
  const signature = decode(parts[2], 64)
  for (const offset of [0, 32]) {
    const n = BigInt('0x' + signature.subarray(offset, offset + 32).toString('hex'))
    check(n > 0n && n < order)
  }
  check(own(body, 'ver'))
  check(body.ver === '0.1', 'unsupported_version')
  check(natural(body.iat))
  return { kid: header.kid, body, signature, input: Buffer.from(parts[0] + '.' + parts[1]) }
}

export function verified(token, jwk) {
  try {
    const key = publicKey(jwk)
    return token.kid === hash(jwk) &&
      verify('sha256', token.input, { key, dsaEncoding: 'ieee-p1363' }, token.signature)
  } catch {
    return false
  }
}

function grantSchema(g) {
  fields(g, 'ver iat iss jti sub sub_jwk aud nbf exp permissions', 'allowances replaces requires')
  check(identifier(g.jti) && digest(g.iss) && digest(g.sub) && sized(g.aud, 512))
  check(natural(g.nbf) && natural(g.exp) && g.iat <= g.nbf && g.nbf < g.exp && g.exp - g.nbf <= 2592000)
  check(thumbprint(g.sub_jwk) === g.sub)
  if (g.replaces !== undefined) {
    list(g.replaces, 64, identifier)
    check(!g.replaces.includes(g.jti))
  }
  if (g.requires !== undefined) check(Array.isArray(g.requires) && g.requires.every(k => k === 'sponsor'))
  const budgets = new Set()
  if (g.allowances !== undefined) {
    list(g.allowances, 64, object)
    for (const a of g.allowances) {
      fields(a, 'id unit limit', 'per_op')
      check(name(a.id) && !budgets.has(a.id) && unit(a.unit) && natural(a.limit))
      check(!own(a, 'per_op') || natural(a.per_op))
      budgets.add(a.id)
    }
  }
  list(g.permissions, 64, object)
  const ids = new Set()
  for (const p of g.permissions) {
    fields(p, 'id resource actions', 'allowances constraints')
    check(name(p.id) && !ids.has(p.id) && sized(p.resource, 1024))
    ids.add(p.id)
    list(p.actions, 32, a => string(a) && a.length && !a.includes('*'))
    if (own(p, 'allowances')) list(p.allowances, 8, id => budgets.has(id))
    if (own(p, 'constraints')) {
      check(object(p.constraints))
      const tests = Object.values(p.constraints)
      check(tests.length >= 1 && tests.length <= 32)
      for (const test of tests) {
        fields(test, 'op value')
        check(string(test.op))
      }
    }
  }
}

function approvalSchema(a) {
  fields(a, 'ver iat iss jti aud grant op_hash terms exp')
  check(identifier(a.jti) && digest(a.iss) && sized(a.aud, 512) && digest(a.grant))
  check(digest(a.op_hash) && digest(a.terms) && natural(a.exp) && a.iat < a.exp && a.exp - a.iat <= 900)
}

function evidenceSchema(e) {
  fields(e, 'ver iat iss jti aud sub cnf claims policy incident_ref exp')
  check(identifier(e.jti) && sized(e.aud, 512) && digest(e.cnf) && natural(e.exp))
  check([e.iss, e.sub, e.policy, e.incident_ref].every(string))
  check(Array.isArray(e.claims) && e.claims.every(string))
}

// The binding checks transport equality. The profile checks the contents of args.
function channelSchema(c) {
  check(object(c))
  switch (c.kind) {
    case 'local':
      fields(c, 'kind adapter session')
      check(string(c.adapter) && string(c.session))
      break
    case 'http':
      fields(c, 'kind htm htu body')
      check(string(c.htm) && string(c.htu) && digest(c.body))
      break
    case 'test':
      fields(c, 'kind')
      break
    default: throw new Refusal('malformed')
  }
}

export function parseRequest(request) {
  check(object(request))
  const token = parseJws(request.invocation, 'invocation')
  const i = token.body
  fields(i, 'ver iat iss grant op_id aud resource action args channel', 'approval evidence')
  check(digest(i.iss) && digest(i.grant) && identifier(i.op_id) && sized(i.aud, 512))
  check(string(i.resource) && string(i.action) && object(i.args))
  channelSchema(i.channel)
  if (own(i, 'approval')) check(digest(i.approval))
  if (own(i, 'evidence')) {
    check(Array.isArray(i.evidence) && i.evidence.length >= 1 && i.evidence.length <= 4 && i.evidence.every(digest))
  }
  let approval
  if (own(request, 'approval')) {
    approval = parseJws(request.approval, 'approval')
    approvalSchema(approval.body)
  }
  const supplied = own(request, 'evidence') ? request.evidence : []
  check(Array.isArray(supplied) && supplied.length <= 4)
  const evidence = supplied.map(raw => {
    const e = parseJws(raw, 'sponsorship')
    evidenceSchema(e.body)
    return e
  })
  check(!!approval === own(i, 'approval') && (!approval || ref(request.approval) === i.approval))
  check(own(i, 'evidence') === own(request, 'evidence') && supplied.length === (i.evidence?.length ?? 0))
  check(supplied.every((raw, index) => ref(raw) === i.evidence[index]))
  return { token, approval, evidence }
}

export function createState(enroll = {}) {
  return {
    enroll: new Map(Object.entries(enroll)), grants: new Map(), byHash: new Map(),
    marks: new Map(), allowances: new Map(), operations: new Map(), used: new Set(),
    heads: new Map(), receipts: [], pending: new WeakMap(),
    clock: -1, busy: false, stopped: false
  }
}

// All state keys here consist of fixed-alphabet components without colons.
const key = (...parts) => parts.join(':')
const ok = () => ({ decision: 'allow', reason: 'ok' })
const deny = reason => ({ decision: 'deny', reason, status: 'none', replayed: false })

function transaction(state, now, work) {
  if (!integer(state?.clock) || state.busy || state.stopped || !natural(now) || now < state.clock)
    return deny('state_unavailable')
  state.busy = true
  state.clock = now
  try {
    return work()
  } catch (error) {
    if (error instanceof Refusal) return deny(error.message)
    state.stopped = true
    return deny('state_unavailable')
  } finally {
    state.busy = false
  }
}

function issuer(state, token) {
  const owner = state.enroll.get(token.body.iss)
  check(owner && token.kid === token.body.iss, 'unknown_issuer')
  check(verified(token, owner.jwk), 'bad_signature')
  return owner
}

function covers(config, pattern, resource) {
  if (own(config.special ?? {}, pattern)) return resource.startsWith(config.special[pattern])
  if (pattern.endsWith('/*')) return prefix(resource, pattern.slice(0, -1))
  return pattern === resource
}

// Compare sets of names. A granted wildcard is not a literal resource.
function authorizes(config, enrolled, granted) {
  if (enrolled === granted) return true
  const special = config.special ?? {}
  if (own(special, granted)) {
    const prefix = special[granted]
    if (own(special, enrolled)) return prefix.startsWith(special[enrolled])
    return enrolled.endsWith('/*') && prefix.startsWith(enrolled.slice(0, -1))
  }
  if (!granted.endsWith('/*')) return covers(config, enrolled, granted)
  return (own(special, enrolled) || enrolled.endsWith('/*')) &&
    covers(config, enrolled, granted.slice(0, -2))
}

function prefix(s, p) {
  return s.startsWith(p) || s === p.slice(0, -1)
}

const marked = (state, g) => state.marks.get(g.iss) >= g.iat

export function activate(state, config, grantJws, now) {
  return transaction(state, now, () => {
    const token = parseJws(grantJws, 'grant')
    const g = token.body
    grantSchema(g)
    if (config.units) {
      check((g.allowances ?? []).every(a => a.unit === 'count' || config.units.includes(a.unit)))
    }
    const owner = issuer(state, token)
    check(g.aud === config.enforcer_id, 'wrong_audience')
    check(g.iat <= now, 'not_yet_valid')
    check(now < g.exp, 'expired')
    for (const p of g.permissions) {
      check(owner.patterns.some(e => authorizes(config, e, p.resource)), 'issuer_not_authorized')
    }
    for (const p of g.permissions) {
      check(p.actions.every(a => own(config.actions, a) && p.resource.startsWith(config.actions[a])))
    }
    const id = key(g.iss, g.jti)
    check(!marked(state, g), 'revoked')
    const h = ref(grantJws)
    const old = state.grants.get(id)
    if (old?.status === 'active' && old.hash === h) return ok()
    check(!old, 'jti_conflict')
    const replaced = (g.replaces ?? []).map(jti => state.grants.get(key(g.iss, jti)))
    check(replaced.every(r => r?.status === 'active' && !marked(state, r.body)), 'unknown_replacement')

    const updates = new Map()
    for (const a of g.allowances ?? []) {
      const k = key(g.iss, a.id)
      const stored = state.allowances.get(k)
      if (stored) {
        check(stored.unit === a.unit, 'allowance_conflict')
        if (stored.limit !== a.limit || stored.per_op !== a.per_op) {
          for (const r of state.grants.values()) {
            if (r.status !== 'active' || r.body.iss !== g.iss || replaced.includes(r) || marked(state, r.body)) continue
            check(!r.body.allowances?.some(b => b.id === a.id), 'allowance_conflict')
          }
        }
      }
      updates.set(k, { ...a, consumed: stored?.consumed ?? 0 })
    }
    const record = { body: g, jws: grantJws, hash: h, status: 'active' }
    state.grants.set(id, record)
    state.byHash.set(key(g.iss, h), record)
    for (const r of replaced) r.status = 'retired'
    for (const [k, v] of updates) state.allowances.set(k, v)
    return ok()
  })
}

function restrict(state, iss, jti, mark) {
  check(digest(iss) && (jti === undefined) !== (mark === undefined))
  if (jti !== undefined) {
    check(identifier(jti))
    const id = key(iss, jti)
    const record = state.grants.get(id) ?? {}
    record.status = 'revoked'
    state.grants.set(id, record)
  } else {
    check(natural(mark))
    state.marks.set(iss, Math.max(mark, state.marks.get(iss) ?? -1))
  }
  return ok()
}

export function revokeLocal(state, { iss, jti, all_at }, now) {
  return transaction(state, now, () => restrict(state, iss, jti, all_at))
}

export function unenroll(state, iss, now) {
  return transaction(state, now, () => {
    restrict(state, iss, undefined, now)
    state.enroll.delete(iss)
    return ok()
  })
}

export function enroll(state, iss, entry, now) {
  return transaction(state, now, () => {
    check(object(entry) && thumbprint(entry.jwk) === iss)
    check(Array.isArray(entry.patterns) && entry.patterns.every(string))
    // A scope change requires removal first (Core 2.1).
    check(!state.enroll.has(iss))
    state.enroll.set(iss, { jwk: { ...entry.jwk }, patterns: [...entry.patterns] })
    return ok()
  })
}

export function revoke(state, config, revocationJws, now) {
  return transaction(state, now, () => {
    const token = parseJws(revocationJws, 'revocation')
    const r = token.body
    fields(r, 'ver iat iss aud', 'jti all')
    check(digest(r.iss) && sized(r.aud, 512))
    check(own(r, 'jti') ? identifier(r.jti) && !own(r, 'all') : r.all === true)
    issuer(state, token)
    check(r.aud === config.enforcer_id, 'wrong_audience')
    check(r.iat <= now, 'not_yet_valid')
    return restrict(state, r.iss, r.jti, r.all ? r.iat : undefined)
  })
}

// A boolean is a supported test result. Undefined means unsupported.
function evaluate(fact, { op, value }) {
  switch (op) {
    case 'eq':
      if ((string(fact) || integer(fact)) && typeof fact === typeof value) return fact === value
      break
    case 'in':
      if (string(fact) && Array.isArray(value) && value.length >= 1 && value.length <= 256 &&
          value.every(string) && distinct(value)) return value.includes(fact)
      break
    case 'max':
      if (integer(fact) && integer(value)) return fact <= value
      break
    case 'min':
      if (integer(fact) && integer(value)) return fact >= value
      break
    case 'between':
      if (integer(fact) && Array.isArray(value) && value.length === 2 &&
          value.every(integer) && value[0] <= value[1]) return value[0] <= fact && fact <= value[1]
      break
    case 'prefix':
      if (string(fact) && string(value) && value.endsWith('/')) return prefix(fact, value)
  }
}

function select(candidates, facts) {
  let reason = 'unsupported_constraint'
  for (const p of candidates) {
    const results = Object.entries(p.constraints ?? {}).map(([k, test]) =>
      evaluate(own(facts, k) ? facts[k] : undefined, test))
    if (results.includes(undefined)) continue
    if (!results.includes(false)) return p
    reason = 'constraint_failed'
  }
  throw new Refusal(reason)
}

function termsFor(op, i) {
  check(object(op.facts) && object(op.charges) && op.charges.count === 1)
  check(Object.entries(op.charges).every(([k, v]) => unit(k) && natural(v)))
  list(op.effects, 5, e => ['read', 'write', 'irreversible', 'spend', 'disclose'].includes(e))
  if (op.effects.includes('spend')) {
    check(unit(op.money_unit) && op.money_unit !== 'count' && own(op.charges, op.money_unit))
  }
  const facts = { ...op.facts }
  if (i.evidence) facts.sponsor_ref = i.evidence[0]
  return { charges: { ...op.charges }, effects: [...op.effects].sort(), facts }
}

function checkEvidence(config, g, evidence, now) {
  if (g.requires?.includes('sponsor')) check(evidence.length, 'evidence_missing')
  if (!evidence.length) return
  check(evidence.length === 1, 'evidence_invalid')
  const token = evidence[0]
  const e = token.body
  const valid = (config.sponsors ?? []).some(s =>
    s.iss === e.iss && s.policy === e.policy && verified(token, s.jwk) &&
    (s.claims ?? []).every(c => e.claims.includes(c)))
  check(valid && e.aud === config.enforcer_id && e.cnf === g.sub &&
    e.iat <= now && now < e.exp && e.exp - e.iat <= 86400, 'evidence_invalid')
}

function standing(effect, budgets, op, p) {
  switch (effect) {
    case 'read':
    case 'write': return true
    case 'irreversible': return budgets.some(b => b.unit === 'count')
    case 'spend':
      if (op.payee_fact && !own(p.constraints ?? {}, op.payee_fact)) return false
      return budgets.some(b => b.unit === op.money_unit && b.per_op !== undefined)
    default: return false
  }
}

function issue(state, config, context, result, now) {
  const { iss, sub, grant, op_id, op_hash, terms } = context
  const { decision, reason, status } = result
  const payload = {
    ver: '0.1', iat: now, enforcer: config.enforcer_id, iss, sub, grant, op_id, op_hash,
    decision, reason, status, terms, prev: state.heads.get(iss) ?? ''
  }
  try {
    const receipt = signJws('receipt', payload, config.enforcer_key)
    const { crv, kty, x, y } = config.enforcer_key
    check(verified(parseJws(receipt, 'receipt'), { crv, kty, x, y }))
    state.receipts.push(receipt)
    state.heads.set(iss, hash(receipt))
    return { ...result, receipt }
  } catch {
    state.stopped = true
    return deny('state_unavailable')
  }
}

export function decide(state, config, request, now) {
  let authenticated = false
  const result = transaction(state, now, () => {
    const { token, approval, evidence } = parseRequest(request)
    const i = token.body
    const record = state.byHash.get(key(i.iss, i.grant))
    check(record, 'unknown_grant')
    const g = record.body
    check(token.kid === g.sub, 'holder_mismatch')
    check(verified(token, g.sub_jwk), 'bad_signature')
    authenticated = true

    const { action, args, aud, grant, op_id, resource, iss } = i
    const op_hash = hash({ action, args, aud, grant, op_id, resource })
    const context = { iss, sub: g.sub, grant, op_id, op_hash, terms: '' }
    try {
      check(aud === config.enforcer_id, 'wrong_audience')
      check(natural(config.max_skew) && Math.abs(now - i.iat) <= config.max_skew, 'stale')
      const channelOK = config.checkChannel ? config.checkChannel(i, request) :
        i.channel.kind === 'test' && request.channel_ok
      check(channelOK === true, 'channel_mismatch')
      const owner = state.enroll.get(iss)
      check(owner, 'unknown_issuer')
      check(record.status !== 'revoked' && !marked(state, g), 'revoked')
      check(record.status !== 'retired', 'replaced')
      check(now >= g.nbf, 'not_yet_valid')
      check(now < g.exp, 'expired')

      const logKey = key(iss, g.sub, op_id)
      const previous = state.operations.get(logKey)
      if (previous) {
        check(previous.op_hash === op_hash, 'op_conflict')
        check(previous.status !== 'reserved', 'in_progress')
        return { ...previous.result, replayed: true }
      }

      check(config.resolve || i.channel.kind === 'test', 'no_permission')
      const op = config.resolve ? config.resolve(i, g.sub, now) : request.operation
      const failure = config.resolve ? op?.resolve_reason : request.resolve_reason
      if (failure !== undefined) throw new Refusal(failure === 'no_permission' ? failure : 'malformed')
      check(object(op) && resource === op.resource, 'no_permission')
      if (config.resolve) check(op.reference != null, 'no_permission')
      const candidates = g.permissions.filter(p => p.actions.includes(action) && covers(config, p.resource, resource))
      check(candidates.length, 'no_permission')
      const terms = termsFor(op, i)
      context.terms = hash(terms)
      const p = select(candidates, terms.facts)
      context.selected = p.id
      checkEvidence(config, g, evidence, now)

      const debits = (p.allowances ?? []).map(id => {
        const k = key(iss, id)
        const budget = state.allowances.get(k)
        check(own(terms.charges, budget.unit))
        return { k, amount: terms.charges[budget.unit] }
      })
      const budgets = debits.map(d => state.allowances.get(d.k))
      for (const [index, b] of budgets.entries()) {
        const charge = debits[index].amount
        check(charge <= b.limit - b.consumed && (b.per_op === undefined || charge <= b.per_op),
          'allowance_exceeded')
      }

      let approvalKey
      if (approval) {
        const a = approval.body
        approvalKey = key(iss, a.jti)
        check(a.iss === iss && approval.kid === iss && verified(approval, owner.jwk) &&
          a.aud === aud && a.grant === grant && a.op_hash === op_hash && a.terms === context.terms &&
          a.iat <= now && now < a.exp && !state.used.has(approvalKey), 'approval_invalid')
      } else if (!terms.effects.every(e => standing(e, budgets, op, p))) {
        return issue(state, config, context, {
          ...deny('approval_required'), decision: 'approval_required', selected: p.id, op_hash, terms
        }, now)
      }

      // Commit only after all checks. No adapter calls during the commit.
      const result = { ...ok(), status: 'reserved', selected: p.id, replayed: false }
      if (config.resolve) result.reference = op.reference
      for (const { k, amount } of debits) state.allowances.get(k).consumed += amount
      if (approvalKey) state.used.add(approvalKey)
      state.operations.set(logKey, { op_hash, status: 'reserved', context, debits })
      state.pending.set(result, logKey)
      return result
    } catch (error) {
      if (!(error instanceof Refusal)) throw error
      const result = deny(error.message)
      if (context.selected) result.selected = context.selected
      return issue(state, config, context, result, now)
    }
  })
  if (result.decision === 'deny')
    result.externalReason = authenticated ? result.reason : 'unauthenticated'
  return result
}

export function finish(state, config, result, outcome, refund, now) {
  return transaction(state, now, () => {
    const logKey = state.pending.get(result)
    const entry = state.operations.get(logKey)
    check(entry?.status === 'reserved' && ['done', 'failed', 'unknown'].includes(outcome))
    const final = issue(state, config, entry.context, {
      ...ok(), status: outcome, selected: entry.context.selected, replayed: false
    }, now)
    if (state.stopped) return final
    if (outcome === 'failed' && refund === true) {
      for (const { k, amount } of entry.debits) state.allowances.get(k).consumed -= amount
    }
    state.pending.delete(result)
    state.operations.set(logKey, { op_hash: entry.op_hash, status: outcome, result: { ...final } })
    return final
  })
}
