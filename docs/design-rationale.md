# Design rationale

Why Errandry looks the way it does. Each choice below was argued over, and several first
answers were thrown away. The discarded answers are listed too, because they are the ones the
next person will propose.

## How the specification was made

The specification was written, then attacked, in rounds. One author drafted. A second reviewed
adversarially and proposed replacement text. Then the roles turned: the second wrote an
independent implementation from the specification alone, without access to the reference code,
and reported every sentence that could be read two ways. Three results of that process are
worth knowing.

- The first draft had sixteen defects that an implementer could not have resolved from the text,
  among them: a duplicate request could pass the duplicate check twice; editing a grant refilled
  its budget; an old grant lived until its replacement was first used.
- The independent implementation passed all 94 vectors of the second draft on its first run, and
  still found six security problems by reading the text as an implementer, including that the
  two valid encodings of one ECDSA signature gave one grant two names.
- A last review of the code before release found that the owner tool could not reach the
  approval flow the documentation promised, that file checks and file operations did not use the
  same descriptor, and that the hook recorded operations as done without seeing them happen.
- One vector added in the third draft (154) failed the reference engine and passed the
  independent verifier unchanged: a grant spelled like an enrolled prefix was accepted although
  it covered the neighbors of the enrolled directory. Two implementations found what one author
  with one test suite did not.

## Choices

**Three roles, not seven.** Owner, Agent, Enforcer. A longer list (principal, authorizer,
authorization server, accountability provider, resource operator) describes real organizations
better and is a framework nobody implements twice the same way. The one distinction kept from
the longer list: authority to grant is separate from authority to attest.

**No new wire protocol.** Discovery, login and transport exist and are converging elsewhere.
What did not exist in a form two parties could test against each other was the decision: given
this grant, this request and this state, allow or deny, with which reason and which state
change.

**The decision includes state.** A pure function from grant and request to allow or deny cannot
express a budget, a one-time approval, a revocation or a retry. Activation, the operation log
and allowance counters are part of the core, and so is the rule that steps 1 to 11 are one
transaction.

**Identity is cheap; authority is narrow.** Anyone can make an agent key. A key proves only
that this is the same agent as before. Everything an agent can do comes from a grant, and a
grant comes from a key the enforcer already enrolled for those resources.

**Grants are activated, then named by hash.** Sending the whole grant with every request made
replacement ambiguous and requests large. Activation gives one moment at which an old grant
stops and a new one starts.

**A reference leaves the signature out.** `ref(jws)` hashes the signing input. Otherwise anyone
who relays a grant can flip the signature to its other valid form and strand every invocation
that names it.

**Effects belong to the action, not to the grant.** A grant cannot declare a deletion harmless.
The enforcer's profile says what an action does. The grant says how much of it is allowed.

**Dangerous effects need standing terms or an approval of the exact operation.** A budget
answers "how much". It does not answer "to whom", so disclosure has no standing authority at
all in 0.1. An approval cannot widen a grant.

**Limits are inclusive integers.** "Under 50,000" is written 49,999 and shown to the owner as
49,999. No floats, no currency rounding, no difference between what is displayed and what is
enforced.

**No policy language in the token.** Six comparison operators over facts the enforcer computes.
A language would be more expressive and would need an interpreter that two implementations
agree on.

**One hop.** Re-delegation is where capability systems get both their power and their unsolved
problems (shared budgets across disconnected parties, revocation of descendants). People do not
attenuate tokens by hand. 0.1 has no parent field.

**Short expiry first, revocation second.** Online revocation checks have a long record of
failing open. The enforcer sits next to the resource, so its own deny list can fail closed.

**Counters are never reset.** An allowance is identified by issuer and id, not by grant. This
closes every way of refilling a budget by editing, expiring or re-issuing.

**A passkey is not a universal approval device.** The first design had the user approve
everywhere with one registered passkey. WebAuthn credentials are bound to one relying party.
The owner key is an ordinary P-256 key that the user enrolls at each enforcer.

**Request proof is one signed object, not HTTP Message Signatures.** RFC 9421 is where request
signing is converging. 0.1 still carries its own invocation object, because the same object
must work over a local pipe and because one decision path means one set of vectors. The
`channel` member binds method, full URI and body hash. A 9421 binding is future work.

**ES256 only.** Hardware key stores on common devices hold P-256 keys.

**Local paths are labelled, not promised.** A hook is not a security boundary and a software
key can be read by anything running as the user. The implementation reports GUARDED and says
why, instead of printing "secure".

**The accountable-person profile is experimental and says so.** Who may sponsor, what proof an
incident needs, cross-border disclosure and liability are open. The profile exists so they can
be argued against running code. It does deliver three things: the service learns no identity,
two services share no person-linked value, and a service cannot invent an incident because the
agent's own signature on the operation is required.

## Things that were proposed and dropped

| Proposal | Why it was dropped |
|---|---|
| The name "Agent Passport" and several others | Already used by projects or drafts in the same field. |
| Mandatory replay rejection on every request | Costly for public reads, and it does not stop two fresh requests from spending the same budget. Replaced by operation ids and atomic allowances where it matters. |
| A separate DPoP profile for ordinary APIs | Two profiles double what a verifier must get right. |
| Receipts that embed facts | A receipt carries hashes. Small sets of facts can still be guessed from a hash, so receipts are treated as sensitive. |
| A real integration with one existing agent protocol in 0.1 | Claiming compatibility with a specification this project had not implemented end to end would be a false claim. |
| A notarized desktop app with hardware keys in 0.1 | Needed for MEDIATED. Not ready, so the tier is not claimed. |
