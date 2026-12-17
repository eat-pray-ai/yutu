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

- **Secrets**: `client_secret.json` and `youtube.token.json` default to `~/.config/yutu/` (or `$XDG_CONFIG_HOME/yutu/`), encrypted at rest with AES-256-GCM (OS keyring with key-file fallback), falling back to CWD for legacy setups. Override via `YUTU_CLIENT` / `YUTU_TOKEN` or manage with `yutu auth login|status|logout`.
- **Build System**: Bazel is primary, standard Go tools also work.
- **BUILD.bazel files are auto-generated** — do NOT create or edit them manually. Run `bazel run //:gazelle` to regenerate.
- After changing dependencies: `bazel run @rules_go//go -- mod tidy -v && bazel mod tidy`.
- **Keep `AGENTS.md` in sync**: Whenever you change directory layout, conventions, commands, scripts, tools, or shared helpers, update the root `AGENTS.md` and any affected subdirectory `AGENTS.md` in the same change.
- See [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md) for the full list of useful build/test/release commands.

## Adding a New YouTube Resource

Every new resource package under `cmd/` must also be registered in:

- **`cmd/resources/resources.go`** — add a blank import (`_ "github.com/eat-pray-ai/yutu/cmd/<resource>"`).

Then regenerate generated files and build definitions:

- Run `go run ./internal/tools/skillgen` (or `bazel run //internal/tools/skillgen`) to regenerate Agent instruction and Skill.
- Run `go run ./internal/tools/cmdtestgen` (or `bazel run //internal/tools/cmdtestgen`) to regenerate smoke tests (`scripts/command-test.sh`).
- Run `bazel run //:gazelle` to regenerate `BUILD.bazel` files.
