# Errandry Core Specification

Version 0.1 (draft 3). Status: experimental. Anything here may change before 1.0.

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are to be read as in RFC 2119 and RFC 8174.

## 1. What this document defines

Errandry lets a person hand a bounded piece of authority to a software agent, and lets the thing
that guards a resource decide, for every single operation, whether that authority covers it.

This document defines:

1. Three roles: Owner, Agent, Enforcer.
2. Five signed objects: Grant, Invocation, Approval, Revocation, Receipt.
3. Three procedures: activate a grant, decide an invocation, revoke. Given the same inputs, the
   same enforcer configuration, the same state and the same time, every conformant enforcer MUST
   reach the same decision, the same reason code and the same state.

It does not define a transport. The same objects travel over a local channel
([local binding](local-binding.md)) or over HTTP ([HTTP binding](http-binding.md)).

### 1.1 What Errandry does not do

These are non-goals. An implementation MUST NOT claim them.

- It does not stop prompt injection. An agent that has been taken over can still do anything its
  grant allows. Errandry bounds the damage and leaves evidence.
- It does not judge whether an allowed sequence of operations is wise. Reading a secret file and
  then sending a message can both be allowed separately.
- It does not protect a resource the agent can reach by another road, for example a browser
  session where the owner is already logged in, or a shell with the owner's full privileges.
  See the protection tiers in the local binding.
- It does not prove who a person is, and it does not assign legal liability.
- It does not protect a request that was denied from being sent again. A denial reserves nothing.
- It does not define new cryptography, a central registry, a universal issuer or a reputation
  system.

## 2. Roles

| Role | What it is | What it holds |
|---|---|---|
| Owner | The person or organization whose authority is being handed out. | An owner key. It signs grants, approvals and revocations. In this document the owner key is called the issuer key. |
| Agent | The software acting for the owner. | An agent key. It signs invocations. |
| Enforcer | The component in front of a resource. It decides and then performs or forwards the operation. | An enforcer key. It signs receipts. It also holds the state in section 8. |

The model that drives an agent is not a role. No decision in this document depends on model
output. An implementation MAY let other software add a denial. Nothing outside this algorithm
can add an allow.

**Authority to grant is separate from authority to attest.** A party trusted to attest something
about the owner (see the experimental [sponsor profile](sponsor-profile.md)) gains no authority to
issue grants.

### 2.1 Enrollment

An enforcer keeps a list of issuer keys it accepts. Each entry holds the public key and the list
of resource patterns that key may grant. A grant signed by a key that is not enrolled has no
effect. Each binding defines how a key gets enrolled and removed. Removing an enrollment is the
recovery path for a lost or stolen owner key: every grant of that key then fails. Removal also
sets the issuer's revoke-all mark (7.1) to the time of removal, so enrolling the same key again
does not bring its old grants back. Narrowing the patterns of an enrollment is done by removing
it and enrolling again.

## 3. Common encoding

### 3.1 Signed objects

Every object is a JSON object carried as a JWS in compact serialization (RFC 7515).

- The protected header MUST be a canonical JSON object (3.2) with exactly three members: `alg`,
  `kid` and `typ`.
- `alg` MUST be `ES256` (RFC 7518). The signature MUST be exactly 64 bytes, `r || s`, with both
  values in the range 1 to n-1; anything else is `malformed`. A signature of the right shape that
  does not verify is `bad_signature`. Both low-S and high-S signatures are valid, and no object
  is identified by its signature bytes (3.4). Other algorithms MUST be rejected in 0.1.
- `typ` MUST be the one expected: `errandry-grant+jws`, `errandry-invocation+jws`,
  `errandry-approval+jws`, `errandry-revocation+jws`, `errandry-receipt+jws`.
- `kid` MUST be the JWK thumbprint (RFC 7638, SHA-256, base64url without padding, 43
  characters) of the signing key.
- The three parts MUST be base64url without padding and without characters outside the
  alphabet. A decoder MUST reject non-canonical encodings (trailing bits that are not zero).

Public keys are P-256 JWKs with exactly `kty` (`EC`), `crv` (`P-256`), `x` and `y`, each
coordinate 32 bytes, and the point MUST be on the curve.

### 3.2 Canonical JSON

The header and the payload MUST each be the JCS serialization (RFC 8785) of the object. A
verifier MUST:

1. Reject bytes that are not valid UTF-8.
2. Parse them as JSON, rejecting duplicate member names.
3. Serialize the result with the rules below and reject the object if the bytes differ.

Rules, which are RFC 8785 with limits that remove every hard case:

- Numbers MUST be integers from -(2^53 - 1) to 2^53 - 1, written without sign for zero, without
  leading zeros, fraction or exponent.
- Member names MUST match `[a-z0-9_]{1,64}`. Members are written in ascending order of their
  bytes.
- Strings are written as RFC 8785 section 3.2.2.2 says: `"` and `\` are escaped with a
  backslash; U+0008, U+0009, U+000A, U+000C, U+000D as `\b`, `\t`, `\n`, `\f`, `\r`; other code
  points below U+0020 as `\u00xx` in lowercase hex; everything else as itself. Strings MUST NOT
  contain unpaired surrogates and MUST NOT exceed 32768 bytes in UTF-8.
- No whitespace between tokens.
- `null` MUST NOT appear anywhere.
- Depth counts enclosing objects and arrays. The top-level object is depth 1; a scalar adds no
  level. Depth MUST NOT exceed 8. Each serialized object (a header, a payload) MUST NOT exceed
  65536 bytes.

### 3.3 Closed schemas

Every object has a closed schema: the tables in this document list every member. A member not
listed, a missing required member (a missing `ver` included), a value of the wrong type or
outside its stated bounds, a duplicate `id`, or a reference to an `id` that does not exist makes
the object `malformed`. Permission ids are unique among the permissions of a grant, and
allowance ids among its allowances; the two sets are separate. There are no extension members in
0.1. A later version changes `ver`.

Common members:

| Member | Type | Meaning |
|---|---|---|
| `ver` | string | MUST be `"0.1"`. Any other value: `unsupported_version`. |
| `iat` | integer >= 0 | Time of signing, seconds since the Unix epoch. |

Identifiers (`jti`, `op_id`) are 16 to 128 characters of `[A-Za-z0-9_-]`. Hashes and
thumbprints are exactly 43 characters of the base64url alphabet.

### 3.4 Hashes

`hash(bytes)` is the base64url (no padding) SHA-256. `hash(object)` is the hash of its canonical
serialization.

`ref(jws)` is the reference to a signed object: the hash of the ASCII bytes of its signing
input, that is the first two parts of the compact serialization with the dot between them.
The signature is left out on purpose. An ECDSA signature has two valid encodings, and a
reference that covered it would let anyone who relays a grant change its name. Wherever this
document says "the hash of the grant", of an approval or of an evidence object, it means `ref`.

The receipt chain (section 9) is the one exception: `prev` is `hash` of the full compact
serialization of the previous receipt as stored.

### 3.5 Time

Time values are integers in seconds. The enforcer's clock is the only clock that counts. The
enforcer stores the largest time it has used. If its clock reads earlier than that value it MUST
deny with `state_unavailable` until the clock catches up or an operator intervenes.

## 4. Grant

A grant says: this issuer lets this agent key do these things at this enforcer until this time.

```json
{
  "ver": "0.1",
  "iat": 1797638400,
  "jti": "g_3q2-7wEAAQIDBAUGBwgJCg",
  "iss": "<thumbprint of the issuer key>",
  "sub": "<thumbprint of the agent key>",
  "sub_jwk": {"kty": "EC", "crv": "P-256", "x": "...", "y": "..."},
  "aud": "https://rail.example",
  "nbf": 1797638400,
  "exp": 1797667200,
  "permissions": [
    {
      "id": "search",
      "resource": "rail:tickets",
      "actions": ["rail.search"]
    },
    {
      "id": "buy",
      "resource": "rail:tickets",
      "actions": ["rail.purchase"],
      "constraints": {
        "train_type": {"op": "in", "value": ["KTX"]},
        "seats": {"op": "max", "value": 1},
        "total_krw": {"op": "max", "value": 49999},
        "departure_date": {"op": "eq", "value": "2026-12-19"}
      },
      "allowances": ["tickets", "spend"]
    }
  ],
  "allowances": [
    {"id": "tickets", "unit": "count", "limit": 1},
    {"id": "spend", "unit": "krw", "limit": 49999, "per_op": 49999}
  ]
}
```

| Member | Required | Rules |
|---|---|---|
| `ver`, `iat` | yes | Section 3.3. |
| `jti` | yes | Grant id chosen by the issuer. |
| `iss` | yes | Thumbprint of the issuer key. MUST equal the header `kid`. |
| `sub` | yes | Thumbprint of the agent key. |
| `sub_jwk` | yes | The agent public key. Its thumbprint MUST equal `sub`. |
| `aud` | yes | Identifier of the one enforcer the grant is for. 1 to 512 bytes. Defined by the binding. |
| `nbf`, `exp` | yes | `iat <= nbf < exp` and `exp - nbf <= 2592000` (30 days). |
| `permissions` | yes | 1 to 64 entries. |
| `allowances` | no | 1 to 64 entries when present. |
| `replaces` | no | 1 to 64 distinct `jti` values this grant retires. MUST NOT contain its own `jti`. |
| `requires` | no | List of evidence kinds. 0.1 defines only `"sponsor"`. |

There is no parent member. A grant is one hop: issuer to agent. (An agent that holds the key can
always act as a proxy for another program. No format prevents that. The rule is about
responsibility: whatever is signed with the agent key is attributed to the grant.)

### 4.1 Permission

| Member | Required | Rules |
|---|---|---|
| `id` | yes | Unique within the grant. `[a-z0-9_]{1,32}`. |
| `resource` | yes | A resource pattern (4.2). 1 to 1024 bytes. |
| `actions` | yes | 1 to 32 distinct action names. Each MUST be defined by an operation profile of the enforcer for that resource, or activation fails. No wildcards. |
| `constraints` | no | Map with 1 to 32 members, from a fact name to one test (4.3). |
| `allowances` | no | 1 to 8 distinct ids of allowances in this grant. Every operation under this permission draws from each of them. |

### 4.2 Resource patterns

A pattern is either an exact resource name or a name that ends in `/*`.

- An exact pattern covers a resource whose name is the same string.
- A pattern `P/*` covers the resource named `P`, the resource named `P/`, and every resource
  whose name starts with `P/`. It does not cover `Pfoo`.

A profile MAY define one further pattern for its own names and MUST say so (the calendar profile
defines `calendar:*`).

An enrolled pattern E authorizes a granted pattern G when every resource covered by G is covered
by E. Concretely:

- G equals E; or
- G is an exact name and E covers that name; or
- G is a subtree `Q/*` and E is a subtree `P/*`, and Q equals P or starts with `P/`; or
- E is a profile pattern, and G is an exact name or a subtree whose names all fall under it.

A profile pattern as G is authorized only by the same pattern. The test is on what the patterns
cover, never on their spelling: with enrollment `fs:/d/*/*` (the subtree of a directory literally
named `*`), the grant `fs:/d/*` is refused although it is spelled like the enrolled `P`, because
as a pattern it covers the siblings of that directory.

### 4.3 Constraint tests

A test is an object with exactly `op` and `value`. The left side is a **fact**: a value the
enforcer derives from its own trusted state for the operation at hand (5.2).

| `op` | Fact type | `value` | Passes when |
|---|---|---|---|
| `eq` | string or integer | same type | fact equals value |
| `in` | string | list of 1 to 256 distinct strings | fact is in the list |
| `max` | integer | integer | fact <= value |
| `min` | integer | integer | fact >= value |
| `between` | integer | list of two integers `[lo, hi]`, `lo <= hi` | `lo <= fact <= hi` |
| `prefix` | string | string ending in `/` | fact starts with value, or fact equals value without its final `/` |

A test is **unsupported** when the profile defines no fact of that name for the operation, the
fact's type does not fit the `op`, the `op` is not in this table, or `value` has the wrong shape.
An unsupported test never passes and is never skipped.

Limits are inclusive. "Under 50,000" is written `max: 49999`. The text shown to the owner is
generated from the same numbers (4.5).

### 4.4 Allowance

An allowance is a counter the enforcer keeps. It is the only way to say "at most".

| Member | Required | Rules |
|---|---|---|
| `id` | yes | `[a-z0-9_]{1,32}`. Unique within the grant. The counter is identified by issuer and `id`, not by grant (7.3). |
| `unit` | yes | `count`, or a unit name defined by an operation profile. `[a-z0-9_]{1,16}`. Units are lower case because they are also member names in the terms object. |
| `limit` | yes | Integer >= 0. Total that may be consumed. |
| `per_op` | no | Integer >= 0. Most that one operation may consume. Absent means no per-operation ceiling. |

### 4.5 Display text

A grant carries no human-readable description. Any text shown to the owner MUST be generated
from the verified object by the component that shows it. A purpose a person typed, or a summary
an agent wrote, is never authority.

## 5. Operation profiles

A resource means nothing to an enforcer until an operation profile defines it. A profile is
published by the enforcer, has a version, and does not change once published. For each action
it states:

- the resource names it applies to
- the argument schema (closed)
- how the concrete resource and its stable reference are derived from the arguments
- the **facts** the enforcer computes, with their types
- the **effects** of the action: a non-empty subset of `read`, `write`, `irreversible`, `spend`,
  `disclose`
- the **charges**: a map from unit to a non-negative integer amount computed from facts. Every
  action charges `count` 1.
- what happens to charges when execution fails
- how the operation is rendered for a person

Effects are properties of the action. A grant cannot declare an action harmless.

0.1 defines three profiles: [files](profiles/files.md), [calendar](profiles/calendar.md) and
[rail booking](profiles/rail.md), a test profile used by the reference booking site.

### 5.1 Stable resource reference

The resource that is checked MUST be the resource that is acted on. A profile defines how the
arguments are resolved to a stable reference before any check: a file is reached through
directory handles that cannot be redirected, a booking refers to an offer the enforcer issued
and whose terms cannot change. The invocation's `resource` MUST equal the concrete resource name
the profile derives, or the result is `no_permission`. An enforcer MUST refuse an operation when
it cannot keep the checked identity through execution.

### 5.2 Facts and charges

Facts and charges are computed by the enforcer from the stable reference and its own state,
inside the transaction of section 6.4. A charge that is negative, that overflows the integer
range, or whose unit a listed allowance needs but the action does not charge, makes the
operation `malformed`.

### 5.3 Dangerous effects

A grant alone is enough for `read` and `write`. For each other effect of the action, either the
selected permission carries **standing authority** for it, or the owner must approve the exact
operation (6.2).

| Effect | Standing authority: the selected permission lists |
|---|---|
| `irreversible` | an allowance with unit `count` |
| `spend` | an allowance whose unit is the money unit the action charges, and that allowance has `per_op` |
| `disclose` | none in 0.1. Always needs an approval. |

Every effect of the action is checked on its own. The counterparty of a `spend` is fixed by the
profile; a profile in which the agent could choose who gets paid MUST expose the payee as a fact
and MUST NOT be granted standing authority without a constraint on that fact.

## 6. Invocation, approval, decision

### 6.1 Invocation

The agent signs one invocation per operation.

```json
{
  "ver": "0.1",
  "iat": 1797640000,
  "iss": "<thumbprint of the issuer key of the grant>",
  "grant": "<hash of the grant JWS>",
  "op_id": "op_Zm9vYmFyYmF6cXV4MTIzNA",
  "aud": "https://rail.example",
  "resource": "rail:tickets",
  "action": "rail.purchase",
  "args": {"offer_id": "of_81c2", "seats": 1},
  "channel": {"kind": "http", "htm": "POST", "htu": "https://rail.example/purchase", "body": "<hash of the request body>"}
}
```

| Member | Required | Rules |
|---|---|---|
| `ver`, `iat` | yes | Section 3.3. |
| `iss` | yes | Issuer of the grant. |
| `grant` | yes | `ref` of the grant used. |
| `op_id` | yes | Chosen by the agent. A retry of the same operation reuses it. |
| `aud` | yes | The enforcer id. |
| `resource`, `action` | yes | What is asked. |
| `args` | yes | Object defined by the profile. |
| `channel` | yes | Object with `kind` and the members the binding defines. |
| `approval` | no | `ref` of the approval presented with this invocation. |
| `evidence` | no | List of 1 to 4 `ref` values of the evidence objects presented with this invocation, in the order presented. The only evidence kind in 0.1 is the sponsorship assertion, and at most one is accepted. |

The header `kid` is the agent key's thumbprint.

The **operation hash** `op_hash` is `hash` of the object with exactly these members taken from
the invocation: `action`, `args`, `aud`, `grant`, `op_id`, `resource`.

### 6.2 Approval

An approval is the owner's consent to one exact operation.

```json
{
  "ver": "0.1",
  "iat": 1797640100,
  "jti": "ap_0123456789abcdef",
  "iss": "<thumbprint of the issuer key>",
  "aud": "https://rail.example",
  "grant": "<hash of the grant JWS>",
  "op_hash": "<operation hash>",
  "terms": "<hash of the terms object>",
  "exp": 1797640400
}
```

All members are required. `iat < exp` and `exp - iat <= 900`.

The **terms object** is `{"charges": <charges map>, "effects": <sorted list>, "facts": <facts map>}`
as computed by the enforcer for the operation.

- An approval is signed by the key that issued the grant. Header `kid` equals `iss`.
- The surface that asks the owner MUST be drawn by a component the owner trusts, from the
  operation and the terms the enforcer reported, and MUST recompute `op_hash` and `terms` itself
  from what it displays. It MUST NOT be drawn by the agent, and MUST NOT sign hashes it was handed
  without the data behind them.
- If the terms have changed when the approval arrives (a fee was added, the price moved), the
  hashes differ and the result is `approval_invalid`.
- An approval is used at most once.
- An approval satisfies section 5.3 and nothing else. It cannot make a constraint pass, cannot
  lift an allowance, and every allowance the permission lists is still charged.

### 6.3 Activation

A grant has no effect until the enforcer has activated it. Activation is how the enforcer learns
of a grant. Invocations then name it by hash.

Input: one grant JWS and `now`. Under the state lock, in order:

1. Parse and check the schema: `malformed`, `unsupported_version`.
2. `iss` MUST equal `kid` and be enrolled: `unknown_issuer`. Verify the signature with the
   enrolled key: `bad_signature`. (That `sub_jwk` is a valid key with thumbprint `sub` is part
   of the schema check of step 1.)
3. `aud` MUST equal the enforcer id: `wrong_audience`. `iat > now`: `not_yet_valid`.
   `now >= exp`: `expired`.
4. Every permission's `resource` MUST be authorized by an enrolled pattern of that key (4.2):
   `issuer_not_authorized`. Then every action MUST be defined by a profile for that resource:
   `malformed`.
5. If the issuer's revoke-all mark is >= the grant's `iat`: `revoked`. Otherwise, if this grant
   is already active, the result is `ok` with no change. Otherwise, if the `jti` is known in
   any set (active with other content, retired or revoked): `jti_conflict`.
6. Every `jti` in `replaces` MUST name a grant of the same issuer that is active now and is not
   covered by the revoke-all mark: `unknown_replacement`. A retired grant cannot be replaced
   again. This keeps replacement a line: two successors of one grant cannot both be live.
   "Active" here and in step 7 means membership in the active set. Passing `exp` does not
   remove a grant from it.
7. For every allowance in the grant, look at the stored definition for `(iss, id)`. If one
   exists with a different `unit`: `allowance_conflict`. If another active grant that this grant
   does not replace (and that the revoke-all mark does not cover) lists the same `id` and the
   stored `limit` or `per_op` differ from this grant's: `allowance_conflict`.
8. Atomically: add the grant to the active set; move every grant named in `replaces` from active
   to retired; store each allowance definition, keeping `consumed`.

Activation is authenticated by the issuer's signature on the grant. Delivering somebody's signed
grant to the enforcer does only what its issuer signed.

### 6.4 Decision

Input: one invocation JWS, optionally one approval JWS and evidence objects, the transport data
the binding needs, and `now`.

Output: a decision (`allow`, `deny` or `approval_required`), exactly one reason code, a status,
and a receipt when section 9 requires one.

The enforcer MUST run steps 1 to 11 as one serializable transaction over the state of section 8
(no other activation, decision or revocation interleaves), in order, and stop at the first step
that fails. Step 12 runs after the transaction commits.

1. **Parse.** Parse the invocation, then the approval, then the evidence, each as encoding,
   then version, then schema: `malformed`, `unsupported_version`. The presence of an approval
   MUST match the presence of `approval` in the invocation and its hash MUST match; the same for
   `evidence`: `malformed`.
2. **Find the grant.** Look up `grant` in the active, retired and revoked sets of issuer `iss`.
   Not found anywhere: `unknown_grant`.
3. **Holder.** The invocation `kid` MUST equal the grant's `sub`: `holder_mismatch`. Verify the
   invocation signature with `sub_jwk`: `bad_signature`. From here on the caller is
   authenticated. Before this point an enforcer MUST NOT reveal anything about the grant.
4. **Audience and freshness.** Invocation `aud` MUST equal the enforcer id: `wrong_audience`.
   `|now - iat| > max_skew`: `stale`. The binding's check of `channel` against the transport MUST
   pass: `channel_mismatch`.
5. **Grant status.** The issuer is no longer enrolled: `unknown_issuer`. The grant is in the
   revoked set, or the issuer's revoke-all mark is >= the grant's `iat`: `revoked`. It is in the
   retired set: `replaced`. `now < nbf`: `not_yet_valid`. `now >= exp`: `expired`.
6. **Duplicate.** Look up `(iss, sub, op_id)` in the operation log. If present with another
   `op_hash`: `op_conflict`. If present with status `reserved`: deny, `in_progress`. If present
   and finished: return the recorded decision, reason, status and receipt, marked
   `replayed: true`, and stop. Nothing executes.
7. **Permission.** Derive the concrete resource and stable reference from `action` and `args`
   (5.1). Collect, in grant order, the permissions whose `resource` covers the concrete resource
   and whose `actions` contain `action`. None, or the invocation's `resource` differs from the
   concrete resource: `no_permission`. Compute facts, effects and charges. A charge that is
   negative or out of range, or a `count` charge other than 1: `malformed`. From this point the
   terms object exists.
8. **Constraints.** For each collected permission, evaluate every test. A permission passes when
   it has no unsupported test and every test passes. Select the first that passes. Rights from
   two permissions are never combined. If none passes: `unsupported_constraint` when every
   collected permission has at least one unsupported test, otherwise `constraint_failed`.
9. **Evidence.** If the grant has `requires`, check each kind as its profile defines:
   `evidence_missing`, `evidence_invalid`.
10. **Allowances and approval.**
    a. For each allowance the selected permission lists, with `charge` the action's charge in
       that allowance's unit: `consumed + charge > limit`, or `per_op` present and
       `charge > per_op`: `allowance_exceeded`.
    b. If an approval is presented, verify it whether or not it is needed: `kid` equals `iss`
       equals the grant's `iss`; signature with the enrolled key; `aud`; `grant`; `op_hash`;
       `terms` equals the hash of the terms object just computed; `iat <= now < exp`;
       `(iss, jti)` not in the used set. Any failure: `approval_invalid`.
    c. For each effect of the action, check 5.3. If any effect lacks standing authority and no
       approval was presented: decision `approval_required`, reason `approval_required`. The
       response carries `op_hash` and the terms object.
11. **Reserve.** Add each charge to its allowance. Add the approval, if any, to the used set.
    Insert `(iss, sub, op_id)` with `op_hash` and status `reserved`. Commit. This commit is the
    moment the operation is authorized. Two invocations that race for the last unit cannot both
    reach it.
12. **Execute and record.** Execute against the stable reference from step 7. Then, in a second
    transaction, set the status to `done`, `failed` or `unknown`; on `failed`, return charges if
    the profile says so; issue the receipt and advance the chain head. The decision is `allow`,
    reason `ok`. On `unknown` (the effect may or may not have happened) charges are kept and
    the operation MUST NOT be run again. If the enforcer stops between step 11 and step 12, a
    reservation it finds on restart MUST be finished as `unknown`.

A failure at any step prevents execution. A denial changes no state except the clock high-water
mark, the receipt chain (section 9) and any rate limit the enforcer applies. A denied or
challenged invocation may be sent again and is evaluated again; this is how a request continues
after the owner approves.

### 6.5 Reason codes

Decision `allow`: `ok`.
Decision `approval_required`: `approval_required`.
Decision `deny`: `malformed`, `unsupported_version`, `unknown_issuer`, `bad_signature`,
`wrong_audience`, `not_yet_valid`, `expired`, `issuer_not_authorized`, `jti_conflict`,
`unknown_replacement`, `allowance_conflict`, `unknown_grant`, `holder_mismatch`, `stale`,
`channel_mismatch`, `revoked`, `replaced`, `op_conflict`, `in_progress`, `no_permission`,
`constraint_failed`, `unsupported_constraint`, `evidence_missing`, `evidence_invalid`,
`approval_invalid`, `allowance_exceeded`, `state_unavailable`.

An enforcer that cannot read or write its state MUST deny with `state_unavailable` at whatever
point that happens.

A denial returned to an authenticated agent MUST carry the reason code.

A caller that fails before the end of step 3 is not authenticated. Telling apart
`unknown_grant`, `holder_mismatch` and `bad_signature` would let anyone holding a candidate
reference test whether a grant exists. A binding MUST answer every invocation failure before the
end of step 3, parse failures included, with the single external code `unauthenticated`, with no
suggested command and no detail, and keep the precise reason for its own logs. The conformance
vectors check the precise reason.

## 7. Revocation and replacement

### 7.1 Revocation

```json
{"ver": "0.1", "iat": 1797650000, "iss": "<issuer thumbprint>", "aud": "https://rail.example", "jti": "g_3q2-7wEAAQIDBAUGBwgJCg"}
```

A revocation has `ver`, `iat`, `iss`, `aud` and exactly one of `jti` (one grant) or `all` (which
MUST be `true`). Under the state lock: parse (`malformed`, `unsupported_version`); `iss` equals
`kid` and is enrolled (`unknown_issuer`); signature (`bad_signature`); `aud`
(`wrong_audience`); `iat > now` (`not_yet_valid`). Then:

- `jti`: add `(iss, jti)` to the revoked set and remove it from the active and retired sets. This
  is permanent and idempotent. Revoking an unknown `jti` is allowed and blocks a later
  activation.
- `all`: set the issuer's mark to the larger of the stored mark and `iat`. Every grant of that
  issuer with `iat <= mark` is revoked from then on, and cannot be activated. A replayed older
  revocation changes nothing. A grant issued in the same second as a revoke-all is revoked; the
  issuer waits one second before issuing again.

The enforcer MUST apply a revocation before it acknowledges it. Every decision that begins after
the acknowledgement MUST see it. An enforcer with several replicas MUST NOT acknowledge until
every replica that can decide will see it.

A binding MAY let the owner add revocations through a separately authenticated control path
without a signature (the local owner tool does). Such a path can only restrict. It MUST NOT
activate or widen a grant.

A revocation does not undo an operation that passed step 11.

Short expiry is the first defense. Revocation is for the time before expiry.

### 7.2 Replacing a grant

To change a grant, the issuer signs a new one with `replaces` naming the old `jti` and activates
it. The old grant stops working at that activation, not at first use.

### 7.3 Allowance continuity

Allowance counters are identified by issuer and allowance id. A replacement grant that keeps
the id `spend` continues the same counter. Raising `limit` raises what remains. A `limit` below
`consumed` leaves nothing. A new id starts a new counter, which is a new budget and MUST be
shown to the owner as one.

Counters are never reset or deleted in 0.1, not when a grant expires and not when it is revoked.
Reusing an allowance id later continues the old count. Operation log entries are never deleted
in 0.1.

## 8. State

All of this is one consistent store under one lock.

| State | Key | Content |
|---|---|---|
| Enrollment | issuer thumbprint | public key, resource patterns |
| Active grants | issuer, `jti` | grant JWS and its hash |
| Retired grants | issuer, `jti` | grant JWS and its hash |
| Revoked set | issuer, `jti` | the grant, if it was known, so that step 3 can still authenticate its holder |
| Revoke-all marks | issuer | time |
| Allowances | issuer, allowance `id` | `unit`, `limit`, `per_op`, `consumed` |
| Operation log | issuer, agent thumbprint, `op_id` | `op_hash`, status, decision, reason, receipt |
| Used approvals | issuer, approval `jti` | present |
| Receipt chain heads | issuer | hash of the last receipt JWS |
| Clock | | largest time used |

## 9. Receipt

A receipt is the enforcer's signed statement of what it decided and what happened.

```json
{
  "ver": "0.1",
  "iat": 1797640001,
  "enforcer": "https://rail.example",
  "iss": "<issuer thumbprint>",
  "sub": "<agent key thumbprint>",
  "grant": "<hash of the grant JWS>",
  "op_id": "op_Zm9vYmFyYmF6cXV4MTIzNA",
  "op_hash": "<operation hash>",
  "decision": "allow",
  "reason": "ok",
  "status": "done",
  "terms": "<hash of the terms object, or empty string>",
  "prev": "<hash of the previous receipt JWS for this issuer, or empty string>"
}
```

All members are required. `status` is `none` (nothing executed), `done`, `failed` or `unknown`.

- A receipt is issued for every invocation that passed step 3, whatever the decision, and for no
  other. Denials and challenges have status `none`. An `in_progress` denial has status `none`.
  A replay returns the stored receipt unchanged and adds nothing to the chain.
- `terms` is the empty string until step 7 has produced the terms object, and its hash from then
  on, for denials too.
- For an `allow`, the receipt is written in the same transaction that records the outcome.
  For a denial after step 3, in its own transaction. If the receipt cannot be stored, the
  enforcer MUST stop authorizing new operations (`state_unavailable`).
- `prev` chains receipts per issuer. Given a trusted head, a missing receipt inside the chain is
  detectable. Deleting the newest receipts or rolling the whole store back is not detectable
  without checkpoints kept elsewhere, which 0.1 does not define.
- A receipt MUST NOT contain file contents, message bodies, credentials or personal data. It
  carries hashes. A hash of a small set of possible values can be guessed, so receipts are
  sensitive records and are given only to the agent that made the invocation and to the owner.

## 10. Security considerations

The [threat model](threat-model.md) is part of this specification. Three points shape everything
above.

1. **Assume the agent is hostile.** Every check is made by the enforcer with its own state and
   its own view of the resource. Nothing the agent says is trusted beyond its signature.
2. **Fail closed.** Unknown members, unsupported constraints, unreadable state and unverifiable
   evidence all deny.
3. **The enforcer is only as strong as its exclusivity.** If the agent can reach the resource
   without passing the enforcer, the algorithm is advisory. Bindings MUST state, per resource
   path, which case holds.

## 11. Conformance

An implementation conforms to Errandry Core 0.1 if it produces, for every vector in
[`conformance/vectors`](../../conformance/vectors), the stated result of every step and the
stated final state. The vector format is described in
[`conformance/README.md`](../../conformance/README.md). A vector supplies the enrollment, the
starting state, and a sequence of steps (activate, invoke, revoke), each with `now` and, for an
invocation, what the profile would report: the concrete resource, facts, effects, charges, the
channel verdict and the outcome of execution.

Concurrency, crash recovery and binding behavior are tested by scenario tests that each binding
defines.
