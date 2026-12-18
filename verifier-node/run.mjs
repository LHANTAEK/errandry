import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { createPublicKey, verify } from 'node:crypto'
import {
  activate, canonical, createState, decide, enroll as enrollIssuer, finish, hash, parseJws, parseRequest,
  revoke, revokeLocal, thumbprint, unenroll, verified
} from './errandry.mjs'

const directory = join(import.meta.dirname, '../conformance/vectors')
const files = readdirSync(directory).filter(f => f.endsWith('.json')).sort()

function equal(got, want) {
  if (got !== want) throw Error('got ' + JSON.stringify(got) + ', want ' + JSON.stringify(want))
}

// Track authenticated requests, completed operations and chain heads separately
// from the verifier's result flags and state.
function authenticate(request, grants, clockOK) {
  if (!clockOK) return
  let token
  try {
    token = parseRequest(request).token
  } catch {
    return
  }
  const i = token.body
  const g = grants.get(i.grant)
  if (!g || g.iss !== i.iss || token.kid !== g.sub || !verified(token, g.sub_jwk)) return
  return { i, g }
}

function audit(state, config, step, result, auth, auditLog) {
  const { heads, completed } = auditLog
  if (result.decision === 'deny')
    equal(result.externalReason, auth ? result.reason : 'unauthenticated')
  if (!auth || result.status === 'reserved') {
    equal(result.receipt, undefined)
  } else {
    const { i, g } = auth
    const { action, args, aud, grant, op_id, resource, iss } = i
    const op_hash = hash({ action, args, aud, grant, op_id, resource })
    const id = [iss, g.sub, op_id].join(':')
    if (result.replayed) {
      const original = completed.get(id)
      equal(!!original, true)
      equal(op_hash, original.op_hash)
      for (const k of ['receipt', 'decision', 'reason', 'status']) equal(result[k], original[k])
    } else {
      const receipt = parseJws(result.receipt, 'receipt')
      const { d, ...jwk } = config.enforcer_key
      equal(receipt.kid, thumbprint(jwk))
      const key = createPublicKey({ key: jwk, format: 'jwk' })
      equal(verify('sha256', receipt.input, { key, dsaEncoding: 'ieee-p1363' }, receipt.signature), true)
      let terms = ''
      if (result.selected || ['constraint_failed', 'unsupported_constraint'].includes(result.reason)) {
        const { facts, charges, effects } = step.operation
        const resolved = i.evidence ? { ...facts, sponsor_ref: i.evidence[0] } : facts
        terms = hash({ facts: resolved, charges, effects: [...effects].sort() })
      }
      const { decision, reason, status } = result
      if (decision === 'allow') {
        equal(['done', 'failed', 'unknown'].includes(status), true)
        equal(completed.has(id), false)
        completed.set(id, { ...result, op_hash })
      } else equal(status, 'none')
      if (decision === 'approval_required') {
        equal(result.op_hash, op_hash)
        equal(hash(result.terms), terms)
      }
      equal(canonical(receipt.body), canonical({
        ver: '0.1', iat: step.now, enforcer: config.enforcer_id, iss, sub: g.sub,
        grant, op_id, op_hash, decision, reason, status, terms, prev: heads.get(iss) ?? ''
      }))
      equal(state.receipts[auditLog.count++], result.receipt)
      heads.set(iss, hash(result.receipt))
    }
  }
  equal(state.receipts.length, auditLog.count)
  equal(state.heads.size, heads.size)
  for (const [iss, head] of heads) equal(state.heads.get(iss), head)
}

function run({ config, enroll, steps }) {
  const state = createState(enroll)
  const grants = new Map()
  const log = { heads: new Map(), completed: new Map(), count: 0 }
  let clock = -1
  for (const [index, step] of steps.entries()) {
    try {
      const { kind, now, expect, ...input } = step
      const clockOK = now >= clock
      clock = Math.max(clock, now)
      let result
      switch (kind) {
        case 'activate':
          result = activate(state, config, input.grant, now)
          if (result.decision === 'allow') {
            const token = parseJws(input.grant, 'grant')
            grants.set(hash(token.input), token.body)
          }
          break
        case 'revoke':
          result = revoke(state, config, input.revocation, now)
          break
        case 'revoke_local':
          revokeLocal(state, input, now)
          continue
        case 'unenroll':
          unenroll(state, input.iss, now)
          continue
        case 'enroll':
          enrollIssuer(state, input.iss, enroll[input.iss], now)
          continue
        case 'invoke': {
          const auth = authenticate(input, grants, clockOK)
          result = decide(state, config, input, now)
          if (result.decision === 'allow' && !result.replayed) {
            equal(result.status, 'reserved')
            equal(result.receipt, undefined)
            equal(state.receipts.length, log.count)
            if (input.outcome !== 'none')
              result = finish(state, config, result, input.outcome, input.refund, now)
          }
          audit(state, config, step, result, auth, log)
          break
        }
        default: throw Error('got ' + kind + ', want known step kind')
      }
      const keys = ['decision', 'reason']
      if (kind === 'invoke') keys.push('status', 'replayed')
      if (Object.hasOwn(expect, 'selected')) keys.push('selected')
      const pick = x => Object.fromEntries(keys.map(k => [k, x[k]]))
      equal(JSON.stringify(pick(result)), JSON.stringify(pick({ replayed: false, ...expect })))
    } catch (error) {
      return 'step ' + index + ' ' + error.message
    }
  }
}

let failures = 0
for (const file of files) {
  const vector = JSON.parse(readFileSync(join(directory, file), 'utf8'))
  const failure = run(vector)
  if (failure) {
    failures++
    console.log(vector.id, failure)
  }
}
console.log(failures ? 'FAIL ' + failures + '/' + files.length : 'PASS ' + files.length + '/' + files.length)
if (failures || !files.length) process.exitCode = 1
