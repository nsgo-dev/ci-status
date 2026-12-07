//go:build !(js && wasm)

package main

// apiBaseURL is the local server for host builds; tests inject a source.
func apiBaseURL() string {
	return "http://127.0.0.1:8099"
}
