package main

import "fmt"

func formatRate(rate *float64) string {
	if rate == nil {
		return "—"
	}
	if *rate >= 0.9995 {
		return "100%"
	}
	return fmt.Sprintf("%.1f%%", *rate*100)
}
