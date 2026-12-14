# Contributing to vpswatch

أهلاً بيك. الشرح الكامل بالعربي في [docs/CONVENTIONS.md](docs/CONVENTIONS.md) و [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md). الملف ده ملخص القواعد اللي بتتطبّق على أي PR.

## Before you start

Read `docs/ARCHITECTURE.md` (what each package may and may not do) and `docs/CONVENTIONS.md` (naming, glossary, git). They are in Arabic. Open an issue before large changes.

## Rules

- **Report-only.** No code that kills, renices, restarts, limits or deletes anything on the host. The API stays read-only.
- **No cgo.** Release builds use `CGO_ENABLED=0`. Do not add a dependency that needs cgo. (`make test` enables cgo for `-race` only.)
- **No TCP listener by default.** Remote access exists only through the `web.listen` modes and their guardrails. Any command line must pass through `redact` before it leaves the agent.
- **No code comments.** The only allowed ones are `IMPORTANT: <reason>`, `shortcut: <limit>, <when to improve>`, and functional directives (`//go:build`, `//go:embed`, `//nolint:<linter> // <reason>`). Explanations belong in `docs/` or an ADR.
- **Units in names.** Every raw number carries its unit: `RSSBytes`, `CPUPct`, `UsageUsec`, `duration_ms`.
- **Use the glossary.** `Group`, not `Service`; `Incident`, not `Spike`. See the table in `docs/CONVENTIONS.md`.
- **Respect package boundaries.** `internal/model` imports nothing from the repo and does no I/O. `internal/analyze` is pure and tested with fixtures. `internal/web` talks to the agent only through `internal/ipc`.
- **Search for an existing helper** before writing a new one.
- **Tests first for `collect` and `analyze`**, against `testdata/`.

## Commits and pull requests

- Conventional Commits, scope is the package: `feat(collect): read cgroup v2 cpu.stat`, `fix(web): reject unknown Host`. English only.
- Branch per feature: `feat/<desc>` or `fix/<desc>`.
- Signed commits are encouraged.
- **No AI attribution** in commits, PRs, issues or comments: no `Co-Authored-By` for an AI, no "Generated with" lines, no session links. A CI check removes such lines and fails PRs whose commits have an AI as author or committer.
- Check your diff for secrets before you push.

## Before you open a PR

```bash
make lint test ui-test
```

`make fmt` fixes formatting. UI changes also need `make ui` to confirm the build works.

## Security issues

Do not open a public issue. See [SECURITY.md](SECURITY.md).
