# Conformance

`vectors/` holds the Errandry Core 0.1 test vectors. Each file is one scenario: a starting
enrollment, then a sequence of steps, each with the result the specification requires.

The expected results are written by hand in `gen/main.go`. They are not produced by running the
reference engine. If your implementation disagrees with a vector, one of the two is wrong, and
the specification text decides which. Please open an issue either way.

## Implementations that pass

| Implementation | Language | Vectors |
|---|---|---|
| `core/` (reference) | Go | all |
| `verifier-node/` (written independently from the specification) | JavaScript | all |

## Running

```
go test ./conformance/            # reference engine
node verifier-node/run.mjs        # independent verifier
```

## Vector format

```jsonc
{
  "id": "074-price-over-limit",
  "title": "50,000 won fails a limit of 49,999",
  "spec": "core 4.3",
  "config": {
    "enforcer_id": "https://rail.example",   // the enforcer's id (aud)
    "max_skew": 60,
    "actions": {"rail.purchase": "rail:"},   // action -> prefix of its resource names
    "special": {"calendar:*": "calendar:"},  // profile-specific patterns (core 4.2)
    "enforcer_key": {"kty": "EC", "crv": "P-256", "x": "", "y": "", "d": ""}  // test key, signs receipts
  },
  "enroll": {
    "<issuer thumbprint>": {"jwk": {}, "patterns": ["rail:tickets"]}
  },
  "steps": []
}
```

The state starts empty except for `enroll`. Steps run in order against the same state.

### Step kinds

| `kind` | Input members | Procedure |
|---|---|---|
| `activate` | `now`, `grant` (compact JWS) | core 6.3 |
| `invoke` | `now`, `invocation`, optional `approval`, `channel_ok`, and either `operation` or `resolve_reason`; `outcome`, `refund` | core 6.4 |
| `revoke` | `now`, `revocation` | core 7.1 |
| `revoke_local` | `now`, `iss`, and `jti` or `all_at` | The restrict-only control path of core 7.1. No result is checked. |
| `unenroll` | `now`, `iss` | Removes the enrollment and sets the revoke-all mark to `now` (core 2.1). No result is checked. |
| `enroll` | `now`, `iss` | Enrolls the key again, with the entry given in `enroll`. No result is checked. |

For `invoke`, the vector plays the part of the binding and the operation profile:

- `channel_ok` is the verdict of the binding's channel check (step 4).
- `operation` is what the profile reports at step 7: `resource` (the concrete resource name),
  `facts`, `effects`, `charges`, and `money_unit` when the action spends. If `resolve_reason` is
  present instead, the profile could not resolve the reference and step 7 fails with that code.
- If the decision is `allow` and the result is not a replay, the operation then "executes" with
  the given `outcome`: `done`, `failed` (charges are returned when `refund` is true), `unknown`,
  or `none`, which means the enforcer stops before step 12 and the operation stays `reserved`.

### Expected result

```jsonc
"expect": {
  "decision": "deny",              // allow, deny, approval_required
  "reason": "constraint_failed",   // core 6.5
  "status": "none",                // invoke only: none, reserved, done, failed, unknown
  "replayed": false,               // invoke only; absent means false
  "selected": "buy"                // invoke only, optional: id of the selected permission
}
```

An implementation must match `decision` and `reason` for every step, and `status` and `replayed`
for `invoke` steps. `selected` is checked when present.

Receipts are not compared byte for byte because ES256 signatures are randomized. An
implementation should check for itself that every invocation that passed step 3 produced a
receipt whose payload matches the result, and that each receipt's `prev` is the hash of the
previous receipt for that issuer.

## What vectors do not cover

Concurrency, crash recovery, real file systems and real HTTP messages. Those are scenario tests
of each binding: see `store/`, `profiles/` and `examples/` in this repository.
