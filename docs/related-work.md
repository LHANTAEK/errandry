# Related work

Errandry is not the first project to work on identity or delegation for agents, and it does not
claim to be. This page says what exists, what Errandry takes from it, and where it differs.
Everything here was read in December 2026. This field moves every week; corrections are welcome.

## The neighbors

| Work | What it settles | What it leaves open, as of 0.1 of this project |
|---|---|---|
| [Web Bot Auth](https://datatracker.ietf.org/doc/html/draft-ietf-webbotauth-httpsig-protocol) (IETF working group) | Which operator's software is knocking, by a signed HTTP request. | Its own text puts end users, authorization and delegation out of scope. |
| [Poppy 1.0](https://personalagentprotocol.org/docs/1.0/spec) (Sierra, Meta) | How a personal agent and a company find each other, sign in without a password, and run exact operations at most once. | Approval by the user is the agent's word in 1.0. User-signed approvals and limited mandates are the first item on its roadmap. The request proof does not cover the body. |
| [AAuth](https://openid.net/wg/aauth/) (OpenID Foundation working group) | Agent identity with per-request signatures, a person server, missions. | No device-side enforcer. No receipts from the resource. |
| OAuth 2.x with [RAR](https://www.rfc-editor.org/rfc/rfc9396), [DPoP](https://www.rfc-editor.org/rfc/rfc9449), [token exchange](https://www.rfc-editor.org/rfc/rfc8693), [RFC 10092](https://datatracker.ietf.org/doc/rfc10092/) | The envelope for structured authorization, key-bound tokens, and chains across domains. | What the contents mean and what a resource must decide for each operation. DPoP covers method and URL, not the body. |
| [MCP authorization](https://modelcontextprotocol.io/specification/latest/basic/authorization) | How a client gets a token for an MCP server. | Which agent is acting for whom within which bounds; expiry and revocation of a task. |
| [AP2](https://ap2-protocol.org/ap2/specification/) | Signed mandates and receipts for payments. | Anything that is not a payment. |
| [Per-call proof for local tools](https://datatracker.ietf.org/doc/html/draft-lee-wimse-local-tool-call-proof-02) (individual draft) | A proof for each local tool call, issued by an authority outside the agent. | How a person creates, changes and revokes the policy; a grant that also works at a remote service. |
| [Agent Passport System](https://datatracker.ietf.org/doc/html/draft-pidlisnyi-aps-03) (individual draft) | Agent passports, faceted delegation, three receipts per action. | A person-held root key, an owner tool, a local enforcer. |
| [KYA-OS](https://github.com/decentralized-identity/kya-os-mcp) (DIF) | Identity and accountability for MCP with DIDs and verifiable credentials. | Needs the DID and credential stack. |
| Capability tokens: [Macaroons](https://research.google/pubs/macaroons-cookies-with-contextual-caveats-for-decentralized-authorization-in-the-cloud/), [Biscuit](https://www.biscuitsec.org/), [UCAN](https://github.com/ucan-wg/delegation) | Tokens the holder can narrow and pass on. | A shared meaning of the restrictions across unrelated services. |
| Sandboxes for agents (the hosts' own, `sandbox-runtime`, `nono`) | A wall around the agent process. | A door in that wall that the owner can open a little, for a while, and close. |

## What Errandry takes

- JWS, JCS, JWK thumbprints, ES256. No new cryptography.
- From OAuth RAR: structured, typed authorization instead of scope strings.
- From payment regulation (PSD2 dynamic linking): an approval is bound to the exact terms, and
  is void when they change.
- From capability systems: authority that is narrowed by adding restrictions, checked where the
  resource lives. And the lesson that end users do not attenuate tokens by hand, so 0.1 is one
  hop.
- From Let's Encrypt: short lifetimes first, revocation second.
- From Certificate Transparency and Sigstore: a threat model that says what is not guaranteed.

## Where Errandry stands

Errandry does not define how an agent and a service find each other, and it does not define a
login. It defines the object that says what was entrusted, the decision the guard of a resource
must reach for each operation, the state that makes limits and revocation real, and the receipt.
It ships that with test vectors and two implementations, and with a tool an ordinary person can
use on their own computer today.

The same grant is meant to ride inside the protocols above: as the user-signed mandate Poppy's
roadmap describes, as RAR `authorization_details`, next to a Web Bot Auth signature. 0.1 has no
adapter for any of them and claims no compatibility. The table in
[the HTTP binding](../spec/v0.1/http-binding.md), section 6, is intent.

If one of these projects grows a user-signed, body-bound, receipt-producing mandate with shared
decision vectors, Errandry should become a profile of it.
