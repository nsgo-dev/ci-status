package main

import (
	"math"
	"testing"
)

func TestIntroAngleEasesOut(t *testing.T) {
	if got := introAngle(0); math.Abs(float64(got-float32(introFrom))) > 1e-4 {
		t.Fatalf("start = %g, want %g", got, float32(introFrom))
	}
	if got := introAngle(introSeconds); math.Abs(float64(got)) > 1e-4 {
		t.Fatalf("end = %g, want 0", got)
	}
	first := math.Abs(float64(introAngle(0.2) - introAngle(0.1)))
	last := math.Abs(float64(introAngle(2.5) - introAngle(2.4)))
	if first <= last {
		t.Fatalf("entrance does not slow down: first %g, last %g", first, last)
	}
}
