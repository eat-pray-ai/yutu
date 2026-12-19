# Yutu

Go CLI + MCP server + Agent for YouTube.

## Quick Reference

- **Build**: `go build -o yutu .` or `bazel build //...`
- **Test**: `go test ./...` or `bazel test //...`
- **Smoke Tests**: `./scripts/command-test.sh`
- **Git Pre-hooks**: `go tool prehooks install` (or `go tool prehooks pre-commit`)
- **Entry Point**: `main.go`

## Directory Index

| Directory                       | Description                                     |
| ------------------------------- | ----------------------------------------------- |
| [cmd/](cmd/AGENTS.md)           | CLI command definitions and MCP tool bindings   |
| [pkg/](pkg/AGENTS.md)           | Core domain logic and shared infrastructure     |
| [internal/](internal/AGENTS.md) | Internal tools (cmdtestgen, prehooks, skillgen) |
| [scripts/](scripts/AGENTS.md)   | Utility scripts and smoke tests                 |
| [docs/](docs)                   | Project documentation                           |

## Documentation

- [docs/FEATURES.md](docs/FEATURES.md) — Feature overview
- [docs/HOW_TO_TEST.md](docs/HOW_TO_TEST.md) — Testing guide
- [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md) — Contribution guidelines
- [docs/BEFORE_RELEASE.md](docs/BEFORE_RELEASE.md) — Pre-release checklist
- [docs/CODE_OF_CONDUCT.md](docs/CODE_OF_CONDUCT.md) — Code of conduct

## Conventions

- **Read first**: Read the relevant subdirectory `AGENTS.md` before editing code there, and read [docs/HOW_TO_TEST.md](docs/HOW_TO_TEST.md) before writing or modifying tests.
- **Reuse & idiomatic design**: Check `pkg/utils/`, `pkg/common/`, and existing package types before adding new helpers or types. Use `With<Name>()` functional options in `pkg/`. Keep CLI flags and APIs minimal and focused on `yutu`.
- **Keep docs in sync**: Update `README.md`, `README_zh.md`, and `internal/tools/skillgen/setup.md` together when user-facing setup/usage changes, and keep affected `AGENTS.md` files in sync with layout or convention changes.
- **Generated files — do NOT hand-edit**:
  - `BUILD.bazel`: regenerate with `bazel run //:gazelle`.
  - Smoke tests (`scripts/command-test.sh`): regenerate with `go run ./internal/tools/cmdtestgen` when CLI commands change.
  - Agent instruction & Skill: regenerate with `go run ./internal/tools/skillgen` when commands or `setup.md` change.
- **Build & dependencies**: Bazel is primary (standard Go tools also work). After changing dependencies, run `bazel run @rules_go//go -- mod tidy -v && bazel mod tidy`.
- **Adding a YouTube resource**: Register `cmd/<resource>` via blank import in `cmd/resources/resources.go`, then run `skillgen`, `cmdtestgen`, and `gazelle`.
- See [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md) for the full list of build, test, and release commands.
