# internal/

Internal tools and private packages. Not importable by external code.

## Tools

| Tool                | Description                                             |
| ------------------- | ------------------------------------------------------- |
| `tools/skillgen/`   | Skill file and Agent instruction generator              |
| `tools/cmdtestgen/` | Command test script generator                           |
| `tools/prehooks/`   | Tiered Git pre-hooks (pre-commit, commit-msg, pre-push) |

Each tool is a standalone `package main` with its own `BUILD.bazel` (auto-generated — do NOT edit manually). `prehooks` is also registered in `go.mod` as a Go `tool` (`go tool prehooks`).
