# Security

Errandry is a security component. Reports of weaknesses are the most useful contribution there is.

## Reporting

Please report privately through GitHub: the repository's **Security** tab, then **Report a
vulnerability**. Do not open a public issue for something exploitable.

Say what you did, what you expected, what happened, and which version or commit. A failing
conformance vector or test is the best possible report.

You can expect a first answer within a week. This is a young project with few maintainers;
there is no bounty.

## What counts

- A way to get an operation allowed that the specification says must be denied.
- A way to make the two implementations in this repository disagree on a vector.
- A way around a limit, an expiry, a revocation or an approval.
- An escape from a granted folder in the files profile.
- A value that lets two services link the same person in the sponsor profile.
- A flaw in the specification itself, even with no code attached.

## What is already known

The specification lists its non-goals (core 1.1), what it does not guarantee (threat model 3)
and its known gaps (threat model 6). The local reference implementation reports every path as
GUARDED, never MEDIATED: read [docs/protection-tiers.md](docs/protection-tiers.md) before
relying on it. Reports that sharpen those lists are welcome too.

## Status

Version 0.1 is experimental. It has not had an outside audit. Do not put it in front of money
or production data yet.
