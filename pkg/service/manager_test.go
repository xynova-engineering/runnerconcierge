package service

import (
	"slices"
	"testing"
)

func TestServiceArgs(t *testing.T) {
	if got := serviceArgs("stop", " mine "); !slices.Equal(got, []string{"stop", "--service", "mine"}) {
		t.Fatalf("named service: %v", got)
	}
	if got := serviceArgs("stop", ""); !slices.Equal(got, []string{"stop"}) {
		t.Fatalf("default service: %v", got)
	}
}
