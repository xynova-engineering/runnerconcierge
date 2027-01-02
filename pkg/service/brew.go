package service

import (
	"regexp"
	"strings"
)

// HomebrewServiceName is the name of the runner in `brew services`.
const HomebrewServiceName = "gitlab-runner"

const (
	kindBrewServices = "brew_services"
	brewStateNone    = "none"
)

var ansiColour = regexp.MustCompile("\x1b\\[[0-9;]*m")

// parseBrewServiceState returns the state column for name in `brew services list` output.
// Homebrew colours that column when the environment forces colour.
func parseBrewServiceState(output, name string) (state string, found bool) {
	for _, line := range strings.Split(ansiColour.ReplaceAllString(output, ""), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != name {
			continue
		}
		if len(fields) == 1 {
			return stateUnknown, true
		}
		return fields[1], true
	}
	return "", false
}

// Registered reports whether the operating system holds a unit for this service.
// Homebrew lists every installed formula that could run as a service, with state
// "none" until someone starts it.
func (o Ownership) Registered() bool {
	return o.Kind != kindBrewServices || !strings.EqualFold(o.State, brewStateNone)
}
