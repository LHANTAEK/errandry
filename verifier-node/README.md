# Independent Errandry verifier

This synchronous ES module implements the Core 0.1 draft 3 decision procedures using Node built-ins.
Tested on Node v23.10.0. No installation or build is needed.

From the workspace root run `node verifier-node/run.mjs`. The runner checks every JSON scenario,
audits signed receipts and per-issuer chains, and checks external invocation denial codes.
Failures identify the vector and zero-based step. A failure or empty suite exits nonzero.

## Using the module

Import from `./verifier-node/errandry.mjs`. Keep state and configuration private to one enforcer.
Use the configuration and enrollment shapes in `conformance/README.md` and integer epoch seconds
for `now`. Supply `config.units` to check declared profile units in addition to `count`.

- Initialize with `createState(enrollments)`. Owner controls call `unenroll(state, iss, now)`
  and `enroll(state, iss, entry, now)`. Remove before changing patterns. Removal advances the
  revoke-all mark and re-enrollment preserves it.
- Call `activate(state, config, grantJws, now)`. Use `ref(compactJws)` on well-formed grants,
  approvals and evidence. It hashes the signing input and performs no verification.
  Receipt links use `hash(storedReceiptJws)` over all three parts.
- Call `decide(state, config, request, now)` with `invocation`, optional `approval`, optional
  `evidence` array and trusted transport data. On denial expose only `externalReason` as the
  binding reason code. Keep `reason` for internal diagnostics and conformance.
- Execute once on a fresh `reserved` result using its reference. Never execute a replay.
  Call `finish(state, config, result, outcome, refund, now)` with the original result and trusted
  profile outcome. If recording fails, execution may already have taken effect.
- Call `revoke(state, config, revocationJws, now)` or owner-authenticated
  `revokeLocal(state, {iss, jti}, now)` (or `all_at` instead of `jti`).

## Trust boundaries

Only the test binding uses vector verdicts and operations. Never forward client JSON as a trusted
request. A binding must supply both `config.checkChannel(invocationBody, request)` and
`config.resolve(invocationBody, sub, now)`. Check binding kind and mapping, validate arguments,
and return profile data with a stable `reference` or `resolve_reason`. For selectable payees the
resolver must identify the payee fact via the internal `payee_fact` property. This property is
local to the adapter and absent from signed schemas. Trusted `config.sponsors` entries contain
`iss`, `jwk`, `policy` and required `claims`.

State is volatile and single-process. This harness provides no durable recovery, real transport,
profile execution or replica coordination. See REPORT.md for interpretations and review findings.
