//go:build !(js && wasm)

package main

// Native builds and tests keep no panel state between runs.
func storedPanels() panelState { return defaultPanels() }

func storePanels(panelState) {}
