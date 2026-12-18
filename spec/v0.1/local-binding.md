# Errandry Local Binding

Version 0.1 (draft 2). Read [core](core.md) first.

This binding puts an enforcer on a personal computer, in front of things the owner wants an
agent to use: folders, the calendar, outgoing messages. It is written for agents people already
run, such as Claude Code, Codex CLI, Gemini CLI and Hermes.

## 1. Parts

```
 Owner ── enrolls key, signs grants, approves ──┐
                                                ▼
 Agent host ── stdio (MCP) ──▶ Adapter ──▶ Enforcer ──▶ files, calendar, mail
     │                                        ▲
     └─ built-in tools ── hook ───────────────┘
```

- **Enforcer.** Runs the core decision algorithm. Holds the state directory, the enforcer key
  and the handles to the resources.
- **Adapter.** One per agent host. Presents the enforcer to the host, as an MCP server over
  stdio and optionally as a pre-tool-use hook. It holds the agent key for that host and signs
  one invocation per call.
- **Owner tool.** The command line the owner uses to enroll, grant, change, revoke and inspect.
  It is the only component that uses the owner key.

The enforcer and the owner tool are trusted. Everything on the host side of the adapter is not.

In 0.1 there is no separate daemon: the adapter process contains the enforcer code. That whole
process is therefore part of the trusted base. Code, environment variables, configuration and
load paths controlled by the host or the agent MUST NOT be able to change what it executes. Where
an implementation cannot show that, it reports at most GUARDED (section 5).

## 2. Identifiers

- Enforcer id (`aud`): `local:` followed by the thumbprint of the enforcer key.
- Each installed adapter has its own agent key, created at install time, and a label chosen by
  the owner (`claude-code`, `codex`). The label is for display. Authority is tied to the key.

A host does not prove what it is. The agent key proves only "the adapter the owner installed
under this label". Every program that can read that adapter's key can act as that agent. An
implementation MUST show this plainly in its status output (section 6).

## 3. Enrollment and the owner key

The owner key SHOULD be created in a hardware key store that requires the owner's presence for
each signature (on macOS: a Secure Enclave key with biometric or password access control). An
agent cannot produce such a signature by pressing a button on screen.

Where no such store is available, the owner key MAY be a file. The implementation MUST then
report the owner key as `software` and MUST NOT report any resource path as MEDIATED (section 5),
because a process running as the owner can read the key and sign its own grants.

Enrollment writes the owner public key and the resource patterns it may grant into the enforcer's
state. Enrollment and its removal are owner-tool operations. Activation (core 6.3) is done by the
owner tool when it creates a grant.

## 4. Invocation channel

The adapter passes the invocation and any approval to the enforcer. The invocation's `channel`
member is:

```json
{"kind": "local", "adapter": "<label>", "session": "<opaque id from the host, or empty>"}
```

The enforcer checks that `kind` is `local` and that `adapter` is the label recorded for the
agent key. Anything else is `channel_mismatch`.

`max_skew` is 60 seconds.

### 4.1 MCP surface

The adapter exposes each profile action as one MCP tool, named after the action with dots
replaced by underscores (`calendar_read`, `fs_write`). A tool's description is fixed text shipped
with the implementation. It MUST NOT include text from grants, files or any other data.

A denial is returned as a tool error whose text begins with the reason code, followed by one
line the owner could act on, for example:

```
no_permission: this agent has no grant for fs.write under /Users/me/Documents.
The owner can allow it with: errandry allow claude-code write ~/Documents --for 2h
```

The suggested command is generated from the operation by the enforcer. Values are shell-quoted,
and a value that contains a control character is replaced by a placeholder.

`approval_required` is returned the same way, after the enforcer has asked the owner through the
owner tool's approval surface and received no approval within its time limit.

### 4.2 Hook surface

For tools built into the host (shell, file edit), the adapter MAY be installed as the host's
pre-tool-use hook. The hook maps the host's tool call to a profile action, runs the same
decision, and answers allow or deny in the host's format. If the call cannot be mapped, the hook
answers deny for hosts and tool classes the owner has put under Errandry, and does not answer for
the rest.

A hook is not a security boundary. Hosts say so in their own documentation. See section 5.

## 5. Protection tiers

For each resource path, an implementation MUST compute and show one of three tiers. A tier is a
statement about that path on this machine now. It is not a property of the product.

| Tier | Meaning | Conditions |
|---|---|---|
| MEDIATED | The agent can reach this resource only through the enforcer. The core guarantees hold. | (a) The owner key is hardware-held with presence required. (b) The agent host runs inside an operating-system sandbox that denies it every other route: direct access to the resource, the Errandry state directory, the adapter's own files, other credentials, and the owner tool. (c) The implementation has verified (b) from the host's effective configuration, not from a file it wrote and hopes is in use. |
| GUARDED | The enforcer sees and decides the agent's normal route to the resource, and a determined or compromised agent may find another. | A hook or MCP tool covers the route, and at least one MEDIATED condition is missing. |
| UNPROTECTED | Errandry does not see this route, or cannot tell. | Anything else. |

The picture to keep in mind: the host's sandbox is the wall and a grant is the door. Errandry
does not build walls. It generates the sandbox settings for supported hosts from the current
grants (read-only roots, writable roots, network) so that the wall and the door agree, and it
checks whether the wall is actually up. Generated settings MUST NOT give the host direct access
to a resource that is meant to be reached through the enforcer.

The 0.1 reference implementation never reports MEDIATED. It has a software owner key and no
verified sandbox check. Every path it covers is GUARDED.

An implementation MUST NOT describe GUARDED or UNPROTECTED paths as secure, enforced or
guaranteed in any user-facing text.

## 6. Owner tool behavior

These are requirements on behavior, not on command names.

1. **Presets.** Common grants are one step: read a folder, read and write a folder, read today's
   calendar. A preset expands to an ordinary grant.
2. **Expiry by default.** A grant created without a duration expires after 8 hours.
3. **Change.** Widening or narrowing produces a replacement grant (core 7.2) and needs the owner
   key. Revoking MUST work from the owner tool without the owner key, through the control path of
   core 7.1.
4. **Revoke all** is one action and takes effect before it returns.
5. **Status** lists, per agent: its grants in generated text, time left, allowance use, the tier
   of each resource path, and how the owner key is held.
6. **Ask rarely.** The owner is asked only when an operation needs an approval under core 5.3 or
   when a grant is widened. The tool does not ask per call for operations a grant already covers.
7. **Log.** Receipts are stored and can be listed and verified offline.

## 7. State

The state directory holds the core state (core 8). Every reader and writer takes one exclusive
lock on a lock file that is never replaced, reloads the state after taking it, and commits by
writing a new snapshot, syncing it, and renaming it over the old one. State files are readable
by the owner only. A missing, unreadable or malformed state file is `state_unavailable`; it is
never treated as empty. Creating fresh state is an explicit owner-tool step.

The lock stops honest processes from racing. It does not stop a hostile process that runs as the
owner.

An agent running outside a sandbox as the owner can delete this directory. That is why condition
(b) of MEDIATED includes it.

## 8. Conformance

A local implementation conforms if it passes the core vectors and the local scenario tests in
`conformance/local`: path traversal and symbolic link escape are refused; a grant change by the
agent's process is refused; revoke-all is seen by the next call from a second adapter process;
two adapter processes racing for one remaining unit do not both succeed; tiers are reported as
this document requires for a software owner key.
