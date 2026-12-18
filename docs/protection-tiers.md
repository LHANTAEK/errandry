# Protection tiers: what Errandry does and does not stop on your computer

Read this before you rely on Errandry for anything that matters.

## The short version

Errandry decides every call an agent makes **through Errandry**. On a normal laptop, an agent
that also has an unrestricted shell can reach the same files without asking. Errandry tells you
which is the case, per path, instead of pretending.

The 0.1 reference implementation reports every local path as **GUARDED**. It never reports
MEDIATED.

## The three tiers

| Tier | What it means for you |
|---|---|
| MEDIATED | The agent has no other road to this resource. The guarantees of the specification hold. |
| GUARDED | Errandry sees and decides the agent's normal road. A compromised or determined agent may find another. |
| UNPROTECTED | Errandry does not see this road at all. |

The exact conditions are in the [local binding](../spec/v0.1/local-binding.md), section 5.

## Why local paths are GUARDED today

1. **The keys and the state are files.** A program running as you can read
   `~/.errandry/owner.key` and sign its own grants and approvals, and can edit or delete the
   state and the receipts. `errandry approve` refuses to run without a terminal, which stops a
   careless script and does not stop a determined program. A key held in hardware that needs your fingerprint for each signature
   closes this. It is planned and not in 0.1.
2. **The agent host may have its own tools.** If your agent has a built-in shell, it can run
   `cat` on a file directly. Errandry's hook covers the host's file tools (read, write, edit).
   It does not cover a shell, and hosts say plainly that hooks are not a security boundary.
3. **Nothing checks the sandbox yet.** Most agent hosts can run inside an operating-system
   sandbox. If that sandbox denies the agent direct access to your files and to
   `~/.errandry`, then Errandry becomes the only door. 0.1 does not generate or verify that
   configuration.

## What you still get at GUARDED

- An agent that goes through Errandry's tools cannot leave the folder you named, cannot follow
  a link out of it, cannot touch dotfiles unless you said so, and cannot replace or delete
  anything without a counted allowance or your approval of that one operation.
- Grants expire by themselves. `errandry revoke --all` works on the very next call.
- Every decision leaves a signed receipt you can list with `errandry log`.
- Resources that the agent can only reach through the enforcer are a different story. The
  booking site in `rail/` holds its own data. There the agent has no other road, and the limits
  in your grant are enforced by the site, not by the agent's good behavior.

## How to get closer to MEDIATED today

- Run the agent host with its sandbox on and its shell restricted to the project folder.
- Remove the host's own file tools, or put them under the Errandry hook, so that Errandry's
  tools are the only way to reach the folders you care about.
- Keep `~/.errandry` out of any folder the agent can read.

## What will change this

Hardware-held owner keys, generated sandbox settings for the main hosts, and a check that the
sandbox is really active. When those exist, a path can be reported as MEDIATED. Until then, it
will not be.
