# Agents

GitLab self-hosted runner setup CLI for macOS and Windows. Humans read [README.md](README.md).

**Load before you operate or change this module:**

1. [.agents/README.md](.agents/README.md)
2. [.agents/skills/runnerconcierge-operator/SKILL.md](.agents/skills/runnerconcierge-operator/SKILL.md) (setup, doctor, status, list)
3. [.agents/skills/runnerconcierge-developer/SKILL.md](.agents/skills/runnerconcierge-developer/SKILL.md) (when changing packages, CLI, or tests)
4. [.agents/skills/gitlab-runner-cli/SKILL.md](.agents/skills/gitlab-runner-cli/SKILL.md) (when changing `gitlab-runner` argv, flags, or compat tests)

## Where agents find the skills

Skills live in `.agents/skills/`. Cursor and Codex read that folder themselves, and Claude Code finds each skill through a link in `.claude/skills/` that each computer makes for itself. Git doesn't track those links. A project that uses this module links them once with [.agents/BOOTSTRAP.md](.agents/BOOTSTRAP.md).

First commit in a clone: `go tool task hooks-install` (Lefthook).

Resolve this module when it is only a Go dependency:

```bash
go list -m -f '{{.Dir}}' github.com/behaviorengineering/runnerconcierge
```

MUST keep host IDE links pointing at this module's `.agents/` tree. MUST NOT copy skill bodies into a host unless links fail and the user approves copy fallback.

## SonarCloud

This repository is scanned by SonarCloud. The SonarCloud organization is `xynova-engineering`. The project key is `xynova-engineering_runnerconcierge`.

SonarCloud uses Autoscan (automatic analysis) on `main` and on pull requests. The quality gate requires new-code security rating A.

This repository has no `providers/switchyard` submodule, so the Switchyard `sonar.exclusions` entry does not apply.
