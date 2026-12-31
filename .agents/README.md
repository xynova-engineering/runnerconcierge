# runnerconcierge skills for AI agents

Operator and developer pack for this module. Canonical source lives here.

**Load order**

1. [skills/runnerconcierge-operator/SKILL.md](skills/runnerconcierge-operator/SKILL.md)
2. [skills/runnerconcierge-developer/SKILL.md](skills/runnerconcierge-developer/SKILL.md) when changing Go or CLI wiring
3. [skills/gitlab-runner-cli/SKILL.md](skills/gitlab-runner-cli/SKILL.md) when changing `gitlab-runner` argv or flag compat tests

Agents find the skills without any setup inside this repository. First commit in a clone: `go tool task hooks-install`.

**Minimal prompt**

> Link the runnerconcierge skills using BOOTSTRAP.md
