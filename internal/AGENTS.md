# internal/

Internal tools and private packages. Not importable by external code.

## Tools

| Tool                | Description                                           |
| ------------------- | ----------------------------------------------------- |
| `tools/skillgen/`   | Skill file and Agent instruction generator            |
| `tools/cmdtestgen/` | Command test script generator                         |
| `tools/prehooks/`   | Tiered Git pre-hooks (pre-commit, commit-msg, pre-push) |

Each tool is a standalone `main.go` with its own `BUILD.bazel` (auto-generated — do NOT edit manually).
