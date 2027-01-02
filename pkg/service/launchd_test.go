package service

import "testing"

func TestParseLaunchctlList(t *testing.T) {
	const output = "PID\tStatus\tLabel\n" +
		"812\t0\tsh.brew.gitlab-runner\n" +
		"-\t0\tgitlab-runner-old\n" +
		"-\t-\tgitlab-runner-idle\n" +
		"903\t0\tgitlab-runner\n"
	tests := []struct {
		label, state string
		up           bool
	}{
		{"gitlab-runner", "running", true},
		{"sh.brew.gitlab-runner", "running", true},
		{"gitlab-runner-old", "running", false},
		{"gitlab-runner-idle", "stopped", false},
		{"runner", "unknown", false},
	}
	for _, tt := range tests {
		state, up := parseLaunchctlList(output, tt.label)
		if state != tt.state || up != tt.up {
			t.Errorf("%s: got %s %v, want %s %v", tt.label, state, up, tt.state, tt.up)
		}
	}
}

func TestParseLaunchctlList_onlySimilarName(t *testing.T) {
	state, up := parseLaunchctlList("812\t0\tsh.brew.gitlab-runner\n", "gitlab-runner")
	if state != "unknown" || up {
		t.Fatalf("took another service's state: %s %v", state, up)
	}
}

func TestLaunchdDefaultConfig(t *testing.T) {
	if got := launchdDefaultConfig("/Library/LaunchDaemons", "/u/config.toml"); got != "/etc/gitlab-runner/config.toml" {
		t.Errorf("daemon config %q", got)
	}
	if got := launchdDefaultConfig("/u/Library/LaunchAgents", "/u/config.toml"); got != "/u/config.toml" {
		t.Errorf("agent config %q", got)
	}
}

func TestOwnershipIsHomebrew(t *testing.T) {
	tests := []struct {
		item Ownership
		want bool
	}{
		{Ownership{ServiceName: "gitlab-runner", Kind: "brew_services"}, true},
		{Ownership{ServiceName: "sh.brew.gitlab-runner", Kind: "launchd"}, true},
		{Ownership{ServiceName: "gitlab-runner", Kind: "launchd"}, false},
	}
	for _, tt := range tests {
		if got := tt.item.IsHomebrew(); got != tt.want {
			t.Errorf("%+v: got %v", tt.item, got)
		}
	}
}
