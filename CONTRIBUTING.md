# Contributing

Thank you for looking. Errandry is a specification first and code second.

## The order of authority

1. The text in `spec/`.
2. The vectors in `conformance/vectors`, which are claims about what the text requires.
3. The implementations.

If code and specification disagree, the code is wrong or the text is unclear. Both are worth an
issue.

## Good first contributions

- A new conformance vector for a case the text decides and no vector covers.
- A third implementation of Core in another language that passes the vectors.
- An adapter for another agent host, or a correction to the install command of an existing one.
- A real operation profile (`spec/v0.1/profiles/`) for a kind of resource you run.
- A translation fix. The English README is the source; the others follow it.

## Changing the specification

Open an issue that states the problem before the solution. A change to `core.md` needs a vector
that fails before and passes after, in both implementations. The Go engine and the Node verifier
were written by different authors on purpose; please do not copy code from one to the other.

## Running everything

```
go test ./...                      # unit tests, scenario tests, reference conformance
node verifier-node/run.mjs         # independent verifier conformance
go run ./conformance/gen           # regenerate vectors after editing gen/main.go
go run ./cmd/errandry demo --fast  # the demo
```

Go 1.25 or newer. Node 22 or newer. No other dependencies.

## Style

Plain English, short sentences. No third-party dependencies in the reference implementation.
Commits are signed off (`git commit -s`), which certifies the
[Developer Certificate of Origin](https://developercertificate.org/). There is no CLA.

## License

Apache-2.0. By contributing you agree that your contribution is licensed under it.
