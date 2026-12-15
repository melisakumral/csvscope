# Contributing

Thanks for taking the time to improve csvscope.

## Development

csvscope uses only the Go standard library. You need Go 1.25 or newer and,
for linting, golangci-lint v2.

```sh
make fmt vet lint test   # or the individual go commands
make demo                # dashboard with the demo file and rules, token "demo"
go test -run XXX -bench . ./internal/profile/   # throughput on a synthetic file
```

The dashboard lives in `internal/server/ui` as plain HTML, CSS and
JavaScript. There is no build step: edit, rebuild the binary, reload.

## Guidelines

- Keep commits small and focused; use Conventional Commit messages
  (`feat(infer): ...`, `fix(ui): ...`, `test(rules): ...`).
- Add a test with every behaviour change. Type inference cases go in
  `internal/infer`, counting and problem rows in `internal/profile`.
- Keep memory independent of the number of rows: anything that grows per
  row needs a cap and an "approximate" flag in the report.
- Demo data must be fictional and use `example.com` addresses.
- Do not add third-party dependencies.
