package main

import "testing"

func floatPtr(v float64) *float64 { return &v }

func TestFormatRate(t *testing.T) {
	cases := []struct {
		in   *float64
		want string
	}{
		{nil, "—"},
		{floatPtr(0.99), "99.0%"},
		{floatPtr(0.9999), "100%"},
		{floatPtr(0), "0.0%"},
	}
	for _, tc := range cases {
		if got := formatRate(tc.in); got != tc.want {
			t.Errorf("formatRate(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
