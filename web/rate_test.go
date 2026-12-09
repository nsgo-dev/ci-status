package main

import "testing"

func TestRepoRateNeedsDecidedRuns(t *testing.T) {
	if got, tint := repoRate(GameRepo{}); got != "—" || tint != gMuted {
		t.Fatalf("empty repo = %q with %v, want a dash and muted", got, tint)
	}
	if got, tint := repoRate(GameRepo{Decided: 2, Rate: 0.5}); got != "50%" || tint != gRed {
		t.Fatalf("half rate = %q with %v, want 50%% and red", got, tint)
	}
	if got, tint := repoRate(GameRepo{Decided: 2, Rate: 1}); got != "100%" || tint != gGreen {
		t.Fatalf("full rate = %q with %v, want 100%% and green", got, tint)
	}
}
