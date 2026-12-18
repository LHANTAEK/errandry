# Independent verifier report, Core 0.1 draft 3

## Result

**PASS 110/110** on Node v23.10.0 with `node verifier-node/run.mjs` (109 at the time of this
report; vector 154 was added from the release blocker below and passed unchanged). I found no
incorrect vectors and changed no inputs or expectations.

The runner checks every specified result field, including optional selections. It tracks
accepted grants, completed operations, clock and chain heads separately, sharing the verifier's
request parser and signature helpers. It verifies receipt signatures, full payloads, terms,
per-issuer links over stored bytes, and byte-for-byte replay without an append. It checks
external denial codes separately from internal reasons. Core 11 mentions final state, but the
format supplies no expected snapshot. These results cover the published assertions and the
additional audits, with no claim about durability, concurrency or real bindings.

Separate in-memory checks with fresh keys passed for re-signed grants, approvals and sponsor
assertions, shared permission and allowance names, empty `ext` rejection, missing `ver`,
subject validation before issuer authentication, mark precedence over a conflicting id,
pre-authentication masking and nested directory patterns.

## Remaining ambiguities and proposed wording

The following wording describes the verifier's interpretation unless noted.

- **Core 6.3 steps 6 and 7.** “Active means membership in the active set at commit.
  Neither passing `exp` nor waiting for `nbf` changes membership. Exclude marked grants from
  replacement targets and allowance conflicts.” This determines whether an expired grant
  still blocks a change to a shared limit.
- **Core 5.2 and 6.4.** “At step 7 require count 1, valid charge amounts and a money charge
  for spend. At step 10a check that every unit needed by the selected permission is present
  before checking any ceiling. Missing units are malformed.” Thus a missing spend charge
  leaves receipt terms empty, while a missing allowance-only unit retains the terms hash.
  Vector 185 checks the reason but cannot distinguish the two stages.
- **Core 4.4 and conformance format.** “Supply the profile unit registry in configuration.
  Reject undeclared units other than count at grant schema validation.” The runner has no
  registry in the supplied format, so it checks unit syntax. The verifier enforces
  `config.units` when supplied.
- **Core 6.5, HTTP 5 and Local 4.1.** “For an invocation, return only `unauthenticated` for
  every failure before completion of step 3, including parse and version failures. Do not
  include a suggested command or diagnostic detail.” Core explicitly names three failures.
  HTTP covers the whole interval.
- **Core 6.1, 6.4 and Sponsor 3 to 4.** “Treat `requires` as a set. In 0.1 accept at most
  one sponsorship assertion. Put its reference in facts before constraint evaluation.
  At step 9 verify any supplied assertion even if optional. Reject extras with
  `evidence_invalid`.” Core permits four references but the sponsor profile defines a
  single `sponsor_ref`. The verifier uses the first reference for terms on a denial.
- **Core 3.5 and 9.** “Check the global clock before parsing each transaction, including
  control operations. On rollback deny without advancing the clock or chain. Preserve any
  outstanding reservation and retry only outcome recording once time recovers.”
- **Files profile and Core 6.2.** “State whether approval authorizes a pathname or a
  particular file version. For version-specific approval include a stable version identifier
  in facts and recheck it on retry.” The current facts can stay identical across file
  replacement between challenge and retry. This is separate from the documented unlink race.

## Security release blocker

1. **The enrollment shortcut can widen directory authority (Core 4.2, 6.3 step 4).**
   Core requires “every resource covered by G is covered by E” but also accepts “G is
   `P`” for enrollment `P/*`. The files profile permits a directory literally named `*`.
   With enrollment `fs:/d/*/*`, the shortcut accepts grant `fs:/d/*` because it equals
   P. That grant also covers `fs:/d/other`, outside the enrolled directory. A restricted
   issuer could authorize a sibling. The verifier enforces set containment and returned
   `issuer_not_authorized` in the fresh-key check. Replace the shortcut with “For an
   exact grant check the concrete name. For a subtree grant `Q/*` under `P/*`, require
   Q equal P or beginning with `P/`. For profile patterns require containment of their
   expansions.” Add this case alongside vector 151.
