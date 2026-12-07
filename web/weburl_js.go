//go:build js && wasm

package main

import "syscall/js"

// apiBaseURL is the page's origin, so API calls stay same-origin.
func apiBaseURL() string {
	location := js.Global().Get("location")
	if location.IsUndefined() || location.IsNull() {
		return ""
	}
	return location.Get("origin").String()
}
