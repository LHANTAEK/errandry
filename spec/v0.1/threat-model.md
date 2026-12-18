# Errandry Threat Model

Version 0.1 (draft 3). Part of the specification. Structure follows RFC 6819 (assumptions, then
threats with impact and countermeasure) and the Sigstore model (what is and is not guaranteed,
and what each compromise costs).

## 1. Assumptions

1. The agent may be fully under an attacker's control at any moment. Published defenses against
   prompt injection have not held against adaptive attackers, so no part of Errandry relies on
   the model behaving.
2. The enforcer, its state and its clock are trusted. Section 4 says what follows if they are not.
3. The owner key is used only by the owner. Section 4 says what follows if it is not.
4. Standard cryptography (ECDSA P-256, SHA-256) is sound.
5. The network is hostile. HTTP bindings run over TLS.

## 2. What Errandry guarantees, when its conditions hold

For a resource path whose only route passes the enforcer:

- G1. An operation runs only if a grant from an enrolled issuer covers it at the time of the
  decision.
- G2. An agent cannot widen, extend or re-create a grant.
- G3. Counted and money limits hold under concurrency and across grant replacement.
- G4. Operations with `spend`, `irreversible` or `disclose` effects run only under explicit
  standing terms in the grant or an owner-signed approval of the exact operation.
- G5. After a revocation is acknowledged, no later decision by that enforcer allows the grant.
- G6. The same operation id never executes twice.
- G7. Every decision on a validly signed invocation leaves a receipt signed by the enforcer.

## 3. What Errandry does not guarantee

- N1. That an allowed operation is what the owner wanted. A hijacked agent can spend the whole
  budget on the wrong thing.
- N2. That a combination of allowed operations is harmless (read a private file, then send an
  allowed message).
- N3. Anything about a route that does not pass the enforcer. See the protection tiers in the
  local binding.
- N4. Who the owner is, or who is liable.
- N5. That an operation already executed can be undone by revocation.
- N6. Confidentiality of what the agent has already read.

## 4. If a component is compromised

| Compromised | Effect | Limit on the damage |
|---|---|---|
| Agent or its host | Any operation inside the current grants. | Grant scope, allowances, expiry, approvals for dangerous effects, receipts. |
| Agent key copied | Same as above, from another process or machine, until expiry or revocation. | Short expiry, revocation, receipts show the use. On HTTP, grants are per audience. |
| Owner key (software-held) | Attacker issues any grant the key is enrolled for. | Remove the enrollment. Hardware-held keys with presence remove this row for remote attackers. |
| Enforcer | All guarantees are void for its resources. Receipts from it cannot be trusted. | Each enforcer guards only its own resources. A compromised enforcer cannot mint authority elsewhere because grants name one audience. |
| Enforcer state lost or rolled back | Without detection: revoked grants and spent allowances come back. | State loss MUST be detected and deny. Rollback detection is not in 0.1 for the local binding and is listed as a known gap. |
| Sponsor | False assertions that a person stands behind an agent; or disclosure without cause. | Sponsor grants nothing. Services choose sponsors. Request counts are published. |
| Release channel | Everything. | Signed releases, pinned versions, a conformance suite adopters run themselves. |

## 5. Threats

`C` is the countermeasure with the spec section that carries it. `NG` marks a non-goal.

### 5.1 Issuing and approving

| Id | Threat | Countermeasure |
|---|---|---|
| T01 | The owner is led to sign a grant for an attacker's agent key. | C: only the owner tool creates grants; it shows the agent label and key thumbprint; default expiry 8 hours (local 6). |
| T02 | The owner signs more than they understand. | C: closed action lists, no action wildcards, presets, text generated from the object (core 4.4). |
| T03 | Text supplied by the agent appears in an approval screen and misleads. | C: approval screens are drawn from facts computed by the enforcer; grants carry no free text (core 4.4, 6.2). |
| T04 | Owner key theft. | C: hardware key with presence; enrollment removal (core 7.2). Software keys cap the tier at GUARDED (local 3). |
| T05 | An action name hides a stronger capability (write that can delete). | C: effects are fixed per action by the profile; destructive actions are separate actions (core 5). |
| T06 | An agent passes its grant to another agent. | C: one hop, no parent member (core 4). Proxying by the key holder is attributed to the grant. |
| T07 | A model translates a spoken wish into a wide grant. | C: only structured grants are signed, and the owner sees generated text. A model may draft, never sign. |

### 5.2 Agent side

| Id | Threat | Countermeasure |
|---|---|---|
| T08 | A hijacked agent acts inside its grant. | NG for prevention (N1). C: bounds in G1 to G4, receipts. |
| T09 | Allowed read plus allowed send equals a leak. | NG (N2). C: `disclose` needs named destinations or an approval (core 5.3). |
| T10 | Agent key theft. | C: short expiry, revocation, per-audience keys on HTTP. |
| T11 | Another program on the machine uses the adapter. | NG on an unsandboxed host. C: status shows it; tiers (local 5). |
| T12 | The agent, refused, takes another road (the owner's browser session, a raw shell). | NG for the protocol (N3). C: tiers say so per path; sandbox settings generated from grants. |
| T13 | A program claims a well-known agent's name. | C: authority is tied to keys; labels are display only (local 2). |

### 5.3 Messages

| Id | Threat | Countermeasure |
|---|---|---|
| T14 | A captured invocation is sent again. | C: `op_id` log returns the recorded result without executing (core 6.3 step 6); `max_skew`. |
| T15 | The body, path or query is changed after signing. | C: `channel` binds method, full URI and body hash (HTTP 3). |
| T16 | What is verified differs from what is executed. | C: canonical payload check (core 3.2); args mapped from the verified message; stable resource reference (core 5.1). |
| T17 | A grant or invocation for one enforcer is accepted by another. | C: `aud` in both (core 6.3 steps 3, 5). |
| T18 | Downgrade to a weaker mode. | C: one algorithm, no negotiation, unknown members rejected (core 3). |
| T19 | Client-supplied time stretches validity. | C: enforcer clock only (core 3.3). |

### 5.4 Enforcer

| Id | Threat | Countermeasure |
|---|---|---|
| T20 | A second route to the resource skips the enforcer. | C: tiers (local 5); HTTP deployments must sweep routes. |
| T21 | The enforcer is tricked into acting on another account's object. | C: the issuer key maps to one account; every reference resolves under it (HTTP 2). |
| T22 | A model sits in the decision path. | C: the algorithm is deterministic. A model may add a denial, never an allow. |
| T23 | Error text carries attacker content back to the agent, or maps the grant for a prober. | C: fixed reason codes; suggested commands generated by the enforcer (local 4.1). |
| T24 | Parallel requests pass a limit before any is recorded. | C: atomic reserve (core 6.3 step 11). |
| T25 | Editing a grant refills its budget. | C: allowances keyed by issuer and id (core 7.3). |
| T26 | A symbolic link or `..` escapes a granted folder. | C: real-path resolution before facts (core 5.1, files profile). |
| T27 | The price changes between approval and purchase. | C: approval binds `terms`; facts recomputed in the atomic step (core 6.2, 6.3). |
| T28 | Receipts are altered or dropped. | C: signed, chained per issuer (core 8). |
| T29 | A lost response leads to a second purchase. | C: same `op_id` returns the recorded result; `unknown` outcomes are never retried automatically. |

### 5.5 Revocation

| Id | Threat | Countermeasure |
|---|---|---|
| T30 | A revoked grant keeps working on another replica. | C: acknowledge only when every replica will see it (core 7.1). |
| T31 | Someone else revokes the owner's grants. | C: revocations are signed by the issuer key. |
| T32 | Revocation arrives mid-task. | NG (N5). Receipts show what completed. |

### 5.6 Sponsor profile

| Id | Threat | Countermeasure |
|---|---|---|
| T33 | Unlimited new agent keys dodge per-key limits. | C: services key limits on the pairwise pseudonym, not the agent key. |
| T34 | Services join their records to track a person. | C: no shared identifier (sponsor 3.1). Residual: sponsor identity, timing. |
| T35 | A service invents an incident to unmask someone. | C: requests need receipts and a policy ground; all are recorded and counted (sponsor 5). Governance is open (sponsor 6). |
| T36 | A person lends their sponsorship. | NG. |
| T37 | The sponsor is compelled to unmask. | Open problem (sponsor 6.4). |

### 5.7 Distribution

| Id | Threat | Countermeasure |
|---|---|---|
| T38 | A poisoned release or look-alike package. | C: the reference implementation has no third-party dependencies; releases are tagged and checksummed; the conformance suite can be run by anyone. |
| T39 | Tool descriptions carry instructions to the model. | C: descriptions are fixed text shipped with the implementation (local 4.1). |

## 6. Known gaps in 0.1

1. Rollback of local state is not detected.
2. The adapter cannot prove which host launched it.
3. No profile covers agents that drive a browser as the user.
4. The sponsor profile has no governance.
5. Only one signature algorithm.
6. The owner has no authenticated way to fetch the whole receipt chain from a remote enforcer.
   Receipt lookup returns one finished operation. Denials are in the chain and not retrievable.
7. Deleting a file checks the target and then removes it by name inside the granted directory.
   A program that renames files in that directory at the same moment can make the removal hit
   another file in the same directory. The directory itself cannot be escaped.
8. An approval of `fs.overwrite` or `fs.delete` names a path, not a version of the file. If the
   file is replaced between the challenge and the approved retry, the approval still applies.
9. Every authenticated denial costs the enforcer a signature and a stored receipt. Rate limits
   on authenticated failures are left to the deployment.

Report a vulnerability as described in [SECURITY.md](../../SECURITY.md).
