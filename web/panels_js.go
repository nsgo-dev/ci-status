//go:build js && wasm

package main

import "syscall/js"

// storedPanels reads the panel state from localStorage; storage that is
// missing or blocked leaves the defaults in place.
func storedPanels() panelState {
	defer func() { _ = recover() }()
	storage := js.Global().Get("localStorage")
	if storage.IsUndefined() || storage.IsNull() {
		return defaultPanels()
	}
	raw := storage.Call("getItem", panelStorageKey)
	if raw.IsNull() || raw.IsUndefined() {
		return defaultPanels()
	}
	return parsePanels(raw.String())
}

func storePanels(state panelState) {
	defer func() { _ = recover() }()
	storage := js.Global().Get("localStorage")
	if storage.IsUndefined() || storage.IsNull() {
		return
	}
	storage.Call("setItem", panelStorageKey, encodePanels(state))
}
