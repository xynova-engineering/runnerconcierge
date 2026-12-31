package service

import "testing"

func TestParseBrewServiceState(t *testing.T) {
	cases := []struct {
		name, output, want string
		found              bool
	}{
		{"coloured none", "Name          Status User File\ngitlab-runner \x1b[39mnone\x1b[0m\n", "none", true},
		{"coloured started", "gitlab-runner \x1b[32mstarted\x1b[0m me ~/Library/LaunchAgents/x.plist", "started", true},
		{"plain", "gitlab-runner none", "none", true},
		{"no state", "gitlab-runner", "unknown", true},
		{"other formula", "gitlab-runner-helper started", "", false},
		{"empty", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, found := parseBrewServiceState(tc.output, "gitlab-runner")
			if got != tc.want || found != tc.found {
				t.Fatalf("got %q %v, want %q %v", got, found, tc.want, tc.found)
			}
		})
	}
}

func TestOwnershipRegistered(t *testing.T) {
	cases := []struct {
		kind, state string
		want        bool
	}{
		{"brew_services", "none", false},
		{"brew_services", "started", true},
		{"brew_services", "error", true},
		{"launchd", "unknown", true},
		{"windows_service", "Stopped", true},
	}
	for _, tc := range cases {
		if got := (Ownership{Kind: tc.kind, State: tc.state}).Registered(); got != tc.want {
			t.Fatalf("%s/%s: got %v want %v", tc.kind, tc.state, got, tc.want)
		}
	}
}
