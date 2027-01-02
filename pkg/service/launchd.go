package service

import "strings"

const (
	kindLaunchd         = "launchd"
	brewLaunchdLabel    = "sh.brew.gitlab-runner"
	systemRunnerConfig  = "/etc/gitlab-runner/config.toml"
	systemLaunchDaemons = "/Library/LaunchDaemons"

	stateRunning = "running"
	stateUnknown = "unknown"
)

// parseLaunchctlList returns the state of label in `launchctl list` output, whose
// columns are PID, last exit status and label. The label must match exactly:
// "gitlab-runner" is also part of names such as "sh.brew.gitlab-runner".
func parseLaunchctlList(output, label string) (state string, processUp bool) {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || strings.Join(fields[2:], " ") != label {
			continue
		}
		processUp = fields[0] != "-" && fields[0] != "0"
		if fields[1] != "-" {
			return stateRunning, processUp
		}
		return "stopped", processUp
	}
	return stateUnknown, false
}

// launchdDefaultConfig returns the config a unit in dir reads when its command has
// no --config: gitlab-runner picks the system config for root, else the user's own.
func launchdDefaultConfig(dir, userConfig string) string {
	if dir == systemLaunchDaemons {
		return systemRunnerConfig
	}
	return userConfig
}

// IsHomebrew reports whether Homebrew manages this service. It appears twice in a
// listing: as the formula, and as the launchd unit Homebrew writes for it.
func (o Ownership) IsHomebrew() bool {
	return o.Kind == kindBrewServices || o.ServiceName == brewLaunchdLabel
}
