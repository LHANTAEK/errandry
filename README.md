<h1 align="center">Errandry</h1>

<p align="center"><b>Give your agent an errand, not your keys.</b></p>

<p align="center">
An open protocol and a small tool for handing an AI agent a bounded piece of your authority:<br>
this folder, for two hours, one ticket under 50,000 won. Signed by you. Checked on every single action.
</p>

<p align="center">
<b>English</b> | <a href="README.ko.md">한국어</a> | <a href="README.zh-CN.md">简体中文</a> | <a href="README.es.md">Español</a> | <a href="README.ja.md">日本語</a>
</p>

<p align="center">
<a href="https://github.com/LHANTAEK/errandry/actions/workflows/ci.yml"><img src="https://github.com/LHANTAEK/errandry/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
<img src="https://img.shields.io/badge/spec-0.1%20experimental-orange" alt="spec 0.1 experimental">
<img src="https://img.shields.io/badge/conformance-110%20vectors%2C%202%20implementations-brightgreen" alt="110 vectors, 2 implementations">
<a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Apache-2.0"></a>
</p>

<p align="center"><img src="docs/assets/demo.gif" alt="A scripted agent reads the folder it was given, is refused everything else, then buys exactly one train ticket inside the limit the owner signed" width="900"></p>

## The problem

You ask an assistant to buy one train ticket. To do that today, it logs in as you. From that
moment it can do everything your password can do, for as long as it likes, and the service on
the other side cannot tell it from you.

Services have noticed. In 2026 a United States appeals court wrote that at the core of a lawsuit between Amazon and an
AI company "was Perplexity's decision not to use a 'user-agent string'"
([opinion](https://cdn.ca9.uscourts.gov/datastore/opinions/2026/08/04/26-1444.pdf)). An airline
rewrote its contract to ban AI agents "whether or not Passenger or another individual supervises
or approves its actions"
([report](https://onemileatatime.com/news/united-airlines-bans-ai-agents-protect-customers/)).
In Korea, within weeks, Naver, Coupang, Korail, Musinsa and all three mobile carriers shut out
one assistant app. The carriers said why: it is hard to confirm "whether it is the customer, and
whether authority was delegated"
([report, in Korean; our translation](https://www.ddaily.co.kr/page/view/2026120411371998928)).

So an agent gets in one of two ways. It impersonates you, or it is blocked. The first is unsafe
for you and opaque to the service. The second throws away what agents are for.

What is missing is the ordinary thing people do every day: **send someone on an errand.** Go
there, do this, spend no more than that, be back by six. A note from a person who answers for
it, that the shopkeeper can check.

## What Errandry is

**A grant.** You sign what an agent may do, where, how much, and until when. The agent cannot
widen it or extend it.

**An enforcer.** The thing that guards a resource (a folder on your Mac, an account at a shop)
checks every operation against the grant, using facts it computes itself and counters it keeps.
It never asks the model whether something is all right.

**A receipt.** The enforcer signs and chains its decision on every request from your agent, so
you can see what the agent did and what it was refused.

It works with the agents people already run. Anyone can build an agent; nobody has to register
it anywhere. An agent's key proves only that the same key is asking again. Everything the agent
can do comes from a grant.

## Try it in 60 seconds

No account, no API key, no model. You need [Go](https://go.dev/dl/) 1.25 or newer, on macOS or Linux.

```sh
go run github.com/LHANTAEK/errandry/cmd/errandry@latest demo
```

That runs the recording above on your machine: the local enforcer, and a test booking service on
127.0.0.1. Every result on screen is a decision they made. Nothing is mocked.

## Use it with your agent

```sh
go install github.com/LHANTAEK/errandry/cmd/errandry@latest   # puts errandry in $(go env GOPATH)/bin

errandry init                                      # your key, an empty state
errandry install claude-code                       # or: codex, gemini, hermes, opencode, goose
claude mcp add --scope user errandry -- errandry mcp --agent claude-code
```

The agent now has Errandry's tools and no grants. Give it an errand:

```sh
errandry allow claude-code read ~/Documents/meetings --for 2h
```

```text
claude-code may now, for 2h 0m:
  - list, read in ~/Documents/meetings; no dotfiles
grant g_KjOWbqgS   stop it with: errandry revoke g_KjOWbqgS
```

When the agent reaches past it, the refusal says exactly what would be needed:

```text
no_permission
The owner can allow it with: errandry allow claude-code read ~/Documents/private --for 2h
```

| You want | You type |
|---|---|
| Let it create files in a folder | `errandry allow claude-code write ~/notes` |
| Also replace files without asking you, at most 5 times | `errandry allow claude-code write ~/notes --overwrite 5` |
| Today's events, from a folder of `.ics` files | `errandry calendar-source ~/calendars` then `errandry allow claude-code calendar today` |
| Approve one replacement or deletion that is waiting | `errandry approve` |
| See what every agent may do | `errandry status` |
| Stop everything, now | `errandry revoke --all` |
| See what happened | `errandry log` |

Grants last 8 hours unless you say otherwise. Dotfiles are left out unless you say `--hidden`.
In a write grant, creating a file is free. Replacing or deleting one waits for you: the agent is
told `approval_required`, and `errandry approve` shows you the exact operation, with the new
content, before you say yes to that one operation.

> **Read this before relying on it.** On a normal laptop, a program running as you can reach
> your files without asking Errandry, and can read Errandry's own key files. An agent with an
> unrestricted shell is such a program. Errandry does not hide that: `errandry status` reports
> the protection tier, and in 0.1 that tier is GUARDED for every local path, not more. See
> [protection tiers](docs/protection-tiers.md).

## How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/architecture-dark.svg">
  <img src="docs/assets/architecture-light.svg" alt="The owner signs a grant, the agent signs each invocation, the enforcer decides and signs a receipt. The core is fixed; bindings and profiles are open." width="900">
</picture>

Three questions, three keys. **What was entrusted?** The owner's signature on the grant.
**Who is asking?** The agent's signature on each invocation. **May this run, now?** The
enforcer's decision, which it signs into a receipt.

The sentence "one KTX seat to Busan today, not a won over 49,999" becomes this permission
inside a grant:

```json
{
  "id": "buy",
  "resource": "rail:tickets",
  "actions": ["rail.purchase"],
  "constraints": {
    "train_type":     {"op": "in",  "value": ["KTX"]},
    "to":             {"op": "eq",  "value": "BUSAN"},
    "seats":          {"op": "max", "value": 1},
    "total_krw":      {"op": "max", "value": 49999},
    "departure_date": {"op": "eq",  "value": "2026-12-19"}
  },
  "allowances": ["tickets", "spend"]
}
```

The names on the left are not what the agent claims. They are **facts the service computes
itself**, from an offer it issued and cannot change. `tickets` and `spend` are counters the
service keeps: one purchase, 49,999 won in total. That is how a limit means the same thing to
the person who wrote it and the service that enforces it.

The core is deliberately small: five signed objects and one decision procedure of twelve ordered
steps. It is the floor, and it does not move. In the test suite, twelve requests race for one
ticket and one wins. A revocation is seen by the next request. Sending the same operation again
returns the recorded result instead of buying twice. Everything else is the ceiling, and it is
open: a new kind of resource is a new profile, a new transport is a new binding, and neither
changes the core.

## For services

An agent acting in your user's account sends an ordinary request with one extra header. It
never holds a password or a session.

```http
POST /purchase HTTP/1.1
Errandry-Invocation: eyJhbGciOiJFUzI1NiIsImtpZCI6...

{"offer_id":"of_0001","seats":1}
```

Your user registered a public key with their account once. The header is the agent's signature
over this exact method, URL and body, under a grant signed by that key. You decide. You keep
the right to refuse any agent for any reason, and you get a signed record of what you allowed.

- [`rail/`](rail) is a test booking service in Go (in memory, with a stand-in for user sign-in) and its scenario tests.
- [`verifier-node/`](verifier-node) is the same decision engine for Node, with no dependencies.
- [HTTP binding](spec/v0.1/http-binding.md) is the specification.

## What it does not do

- **It does not stop prompt injection.** A hijacked agent can still do anything its grant
  allows. Errandry bounds the damage and leaves evidence.
- **It does not judge combinations.** Reading a private file and then sending an allowed message
  are two allowed operations.
- **It does not guard a road that goes around it.** A browser where you are already logged in, a
  raw shell: Errandry says so, per path.
- **It does not prove who you are or decide who is liable.**
- **It is not audited.** 0.1 is experimental. Do not put it in front of money or production data.

The [threat model](spec/v0.1/threat-model.md) lists every guarantee, every non-goal and every
known gap.

## Why trust the specification

The reference engine (Go) and the verifier (JavaScript) were written by different authors. The
second worked from the specification text alone and was not allowed to read the first's code.
Both pass the same [110 vectors](conformance), whose expected results are written by hand.
Adversarial review and the second implementation produced 23 findings across the specification
and the reference engine, all fixed before 0.1. One was a real hole in the reference engine that
its own tests had missed.
The story is in [design rationale](docs/design-rationale.md).

Neither implementation has a third-party dependency.

## Where this sits

Errandry is not another agent identity scheme and not a new login. Signed requests, discovery
and sign-in are being settled by [Web Bot Auth](https://datatracker.ietf.org/doc/html/draft-ietf-webbotauth-httpsig-protocol),
[Poppy](https://personalagentprotocol.org/docs/1.0/spec), [AAuth](https://openid.net/wg/aauth/)
and OAuth. Errandry is the part they leave open: a grant a person signs, the decision a resource
must reach for each operation, and the receipt. It is written to ride inside them.
[Related work](docs/related-work.md) has the comparison, including where others are ahead.

## Status and roadmap

| | |
|---|---|
| Now (0.1) | Core, local binding (files, calendar), HTTP binding, test booking site, 110 vectors, two implementations |
| Experimental | Sponsor profile: a service learns that an accountable person stands behind an agent, and learns no name |
| Next | Owner key in hardware with a fingerprint per signature. Generated sandbox settings for agent hosts. Mail and messaging profiles. Prebuilt binaries. |
| Later | A binding over HTTP Message Signatures. Adapters for Poppy and OAuth. Grants that pass through more than one agent. |

## Documents

| Specification | Guides |
|---|---|
| [Core](spec/v0.1/core.md) | [Protection tiers](docs/protection-tiers.md) |
| [Local binding](spec/v0.1/local-binding.md) | [Design rationale](docs/design-rationale.md) |
| [HTTP binding](spec/v0.1/http-binding.md) | [Related work](docs/related-work.md) |
| [Sponsor profile](spec/v0.1/sponsor-profile.md) | [Conformance vectors](conformance) |
| [Threat model](spec/v0.1/threat-model.md) | [Security policy](SECURITY.md) |

## Contributing

A third implementation, a new vector, an adapter for another agent host, a profile for a
resource you run: see [CONTRIBUTING.md](CONTRIBUTING.md). Found a weakness? See
[SECURITY.md](SECURITY.md).

The name comes from *errand*. In Korean the word is 심부름: a small task, done for someone, with
a note in hand.

## License

[Apache-2.0](LICENSE)
