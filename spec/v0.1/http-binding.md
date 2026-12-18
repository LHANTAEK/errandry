# Errandry HTTP Binding

Version 0.1 (draft 2). Read [core](core.md) first.

This binding puts an enforcer in front of an HTTP service, so that an agent can act inside a
user's account without ever holding the user's password or session.

## 1. Identifiers and discovery

- Enforcer id (`aud`): the origin of the service, for example `https://rail.example`.
- The service publishes `/.well-known/errandry.json`:

```json
{
  "ver": "0.1",
  "enforcer": "https://rail.example",
  "enforcer_key": { "kty": "EC", "crv": "P-256", "x": "...", "y": "..." },
  "profiles": ["https://rail.example/errandry/profiles/rail.json"],
  "endpoints": {
    "enroll": "https://rail.example/account/errandry/keys",
    "activate": "https://rail.example/errandry/grants",
    "revoke": "https://rail.example/errandry/revoke",
    "receipt": "https://rail.example/errandry/receipt"
  },
  "sponsors": []
}
```

## 2. Who may issue grants

In 0.1 the issuer is always a user key. The user, signed in to the service in the ordinary way,
registers the public half of their owner key at the `enroll` endpoint. The service records it
against exactly one account, with the resource patterns it may grant. Removing the key there is
the recovery path (core 2.1).

The enforcer maps the issuer key to that account. Every object reference in an operation is
resolved under that account and all state is kept per issuer, so an agent cannot reach another
account's data by naming it. The agent never authenticates as the user.

Grants signed by the service itself on the user's behalf are left to a later version, because a
key shared by many accounts needs an account member in the grant.

## 3. Activation

`POST` the grant JWS as the body to the `activate` endpoint, `Content-Type: application/jose`.
The response is 204 on `ok`, otherwise the problem document of section 5. Anyone may deliver a
grant; it is authenticated by its issuer's signature (core 6.3).

## 4. Sending an operation

The agent sends an ordinary HTTP request and these headers:

| Header | Content |
|---|---|
| `Errandry-Invocation` | The invocation JWS |
| `Errandry-Approval` | An approval JWS, when one is presented |
| `Errandry-Evidence` | An evidence JWS, when the grant requires one |

Each header MUST appear at most once. The headers together MUST NOT exceed 16384 bytes; a
service answers 431 before any processing if they do.

The invocation's `channel` member is:

```json
{"kind": "http", "htm": "POST", "htu": "https://rail.example/purchase?x=1", "body": "<hash of the content bytes>"}
```

The enforcer checks, or the result is `channel_mismatch`:

- `htm` equals the request method, in upper case.
- `htu` equals the enforcer's configured origin followed by the request target exactly as
  received in origin form: path and query, byte for byte. No decoding, no reordering, no
  normalization. The origin is configuration; it is never taken from a `Host` or forwarding
  header.
- The request target MUST NOT contain a dot segment, an encoded slash or backslash, or the same
  query parameter twice.
- `body` equals `hash` of the content bytes after transfer decoding. For no content it is the
  hash of zero bytes. A request with `Content-Encoding` is refused.

The profile maps the request to `resource`, `action` and `args` with a closed schema, and the
enforcer MUST check that the mapping equals the values in the invocation. Request data that
would change what is executed and is not part of that mapping (other headers, cookies) MUST be
ignored by the service on Errandry routes.

`max_skew` is 60 seconds. Requests MUST use TLS.

## 5. Answers

- Allowed: the service's normal response, plus `Errandry-Receipt` with the receipt JWS.
- Denied: status 403, `Content-Type: application/problem+json` (RFC 9457), with `type`
  `https://errandry.dev/reasons/<code>`, member `reason` with the code, and the receipt when
  core section 9 requires one. A failure before the end of step 3 is answered with the single
  code `unauthenticated` (core 6.5).
- Approval required: status 403 with reason `approval_required` and members `op_hash` and
  `terms` (the terms object itself). The agent's runtime hands these and the operation to the
  owner's side, which shows them, recomputes both hashes, signs an approval, and lets the agent
  send the request again with the same `op_id`.
- A repeated `op_id` with the same operation returns the recorded result and receipt, with
  `Errandry-Replayed: true`. It does not run again.

### 5.1 Receipt lookup

An agent whose response was lost asks what happened by sending a new signed invocation to the
`receipt` endpoint: action `errandry.receipt`, resource `errandry:receipts`, args
`{"op_id": "<the original op_id>"}`, with its own fresh `op_id` and channel. The enforcer runs
steps 1 to 5 of the decision and then returns the stored receipt for
`(iss, sub, args.op_id)`, or 404. This action needs no permission, has no effect, is not
recorded in the operation log, and creates no receipt of its own.

## 5.2 Revocation

`POST` a revocation JWS as the body to the `revoke` endpoint. The response is 204 once every
decision-making replica will see it.

## 6. Running next to existing agent protocols

Errandry objects do not depend on how the agent and the service found each other.

| Existing protocol | Where the Errandry objects go | What Errandry adds |
|---|---|---|
| Poppy 1.0 | Grant as the user-signed mandate its roadmap describes; invocation next to `Poppy-Session` | Body-bound proof, owner-signed limits, enforcer receipts |
| AAuth | Grant referenced from a mission; enforcer acts as the resource | Decision semantics and atomic allowances |
| OAuth with RAR | Grant content as `authorization_details`; grant JWS as the access token or next to it | Per-operation decision and receipts |
| Web Bot Auth | Unchanged. It tells the service which operator is knocking. Errandry tells it what the user allowed. | Delegation and limits |

These rows are illustrations of intent. 0.1 ships no adapter for them and claims no compatibility.

## 7. Conformance

An HTTP implementation conforms if it passes the core vectors and the HTTP scenario tests in
`conformance/http`: a changed body, method, path or query is refused; a valid request repeated
with the same `op_id` executes once; two concurrent purchases against one remaining ticket
produce one success; a revocation is seen by the next request; a lost response can be recovered
through receipt lookup without a second execution; an offer that belongs to another account is
refused; a request with a duplicated Errandry header or query parameter is refused.
