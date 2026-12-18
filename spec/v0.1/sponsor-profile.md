# Errandry Sponsor Profile (experimental)

Version 0.1 (draft 2, experimental). Read [core](core.md) first. This profile is the least settled
part of Errandry. It exists so the hard questions can be tested against running code.

## 1. The problem

Sometimes an agent acts where its owner has no account: it asks a shop a question, requests a
quote, makes a reservation as a guest. The service does not know the owner and should not need
to. It does want to know that somebody answerable stands behind the agent, and that there is a
way to reach that person if something goes badly wrong.

## 2. Roles

A **sponsor** is a party that knows the owner (a wallet provider, an employer, an identity
service, an assistant vendor) and is willing to say so under a published policy.

A sponsor attests. It does not grant. A sponsor's signature never gives an agent permission to do
anything. The service's own guest policy, expressed as a grant issued by the service, does that.

## 3. Sponsorship assertion

```json
{
  "ver": "0.1",
  "iat": 1797638400,
  "jti": "sp_0123456789abcdef",
  "iss": "https://sponsor.example",
  "aud": "https://shop.example",
  "sub": "<pairwise pseudonym: stable for this owner at this audience, different at every other>",
  "cnf": "<thumbprint of the agent key used at this audience>",
  "claims": ["human_backed", "incident_resolvable"],
  "policy": "https://sponsor.example/policy/2026-12",
  "incident_ref": "<opaque reference the sponsor can map back>",
  "exp": 1797642000
}
```

Carried as a JWS with `typ` `errandry-sponsorship+jws`, signed by the sponsor, in the
`Errandry-Evidence` header. Its `ref` is listed in the invocation's `evidence` member, so the
agent's signature binds it to the operation, and the receipt's `terms` covers it through the
fact `sponsor_ref` (the assertion hash). A service configures the sponsors it accepts as tuples
of sponsor id, key, and policy URI, and publishes the list in its discovery document.

- `human_backed`: the sponsor has an ongoing relationship with a person who set this agent in
  motion.
- `incident_resolvable`: the sponsor keeps the mapping from `incident_ref` to that person and
  will act on a valid incident request under `policy`.

### 3.1 No shared identifier

Two services that compare notes MUST NOT find a common value that is tied to the owner. For an
owner acting at two audiences, all of these differ: `sub`, `cnf` (the agent uses a different key
at each audience), `incident_ref`, `jti`, and the grant and receipt hashes that derive from
them. Values that are the same for everyone (the version, the sponsor's id and key, the policy
URI) are shared by design, so a sponsor with few users narrows the crowd. Timing and network
metadata are outside what this profile can hide.

The sponsor MUST NOT be contacted by the service during normal operation. The assertion is
verified offline. An honest service therefore does not tell the sponsor when or how often an
assertion is used. Nothing here stops a service and a sponsor that choose to share records.

## 4. Check at the enforcer

When a grant has `"requires": ["sponsor"]`, step 9 of the core algorithm checks: the assertion's
signature against an accepted sponsor key; `aud` equals the enforcer id; `cnf` equals the
invocation's `kid`; `iat <= now < exp` and `exp - iat <= 86400`; `policy` equals the configured
one; the claims the service requires are present. No assertion: `evidence_missing`. Any failed
check: `evidence_invalid`.

A service keys its guest limits on `(sponsor, sub)`, not on the agent key.

## 5. Incident request

After an incident the service may ask the sponsor to resolve an `incident_ref`. The request is a
JWS with `typ` `errandry-incident+jws`, signed by the service's enforcer key. It contains a
request id, the `incident_ref`, a ground under the sponsor's policy, and for each operation
complained of: the agent-signed invocation, the assertion, the grant and the receipt.

The sponsor MUST check that the request is signed by the audience the assertion was issued for;
that the assertion is its own; that each invocation is signed by the key in the assertion's
`cnf` and lists the assertion's hash; that each receipt verifies and matches its invocation;
that the request id is new; and that the ground is one its policy accepts. The agent's own
signature on the invocation is what shows the operation was really asked for: a service cannot
invent it. A service's signature alone proves nothing about what the agent did.

The sponsor MUST record every request with its outcome, refusals included, and MUST publish the
counts of requests received, refused and resolved.

What the sponsor does next (contact the person, pass a message, disclose an identity to the
service, disclose to an authority only) is the sponsor's policy and the law that applies to it.

## 6. What is not solved

This list is the reason the profile is experimental.

1. **Who may be a sponsor.** No governance is defined. Each service picks.
2. **The standard of proof** for an incident request, the right of the person to be heard, and
   appeal.
3. **Cross-border disclosure.** A sponsor in one country and a service in another may face
   conflicting law.
4. **The sponsor as a point of pressure.** A party that can unmask can be compelled to unmask.
   A design in which the sponsor itself cannot link the assertion to the person, and unmasking
   needs several parties, is future work.
5. **Lending.** A person can lend their sponsorship to someone else's agent.
6. **Liability.** An assertion states a relationship under a policy. It does not decide who pays.

## 7. Conformance

The reference booking site and test sponsor MUST demonstrate four outcomes with synthetic
identities: an unknown sponsor is refused; an accepted sponsor is honored and the service learns
no identity; an incident request that is not from the audience or has no valid receipt is
refused; a valid incident request is resolved and recorded. A fifth test gives two services
every object they received and checks that no value is common to both.
