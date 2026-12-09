//go:build js && wasm

package main

import (
	"syscall/js"
	"testing"
)

// withLocalStorage replaces globalThis.localStorage with the given property descriptor for the test.
func withLocalStorage(t *testing.T, descriptor js.Value) {
	t.Helper()
	global := js.Global()
	object := global.Get("Object")
	original := object.Call("getOwnPropertyDescriptor", global, "localStorage")
	descriptor.Set("configurable", true)
	object.Call("defineProperty", global, "localStorage", descriptor)
	t.Cleanup(func() {
		if original.IsUndefined() {
			global.Get("Reflect").Call("deleteProperty", global, "localStorage")
			return
		}
		object.Call("defineProperty", global, "localStorage", original)
	})
}

func throwingFunction() js.Value {
	return js.Global().Get("Function").New("throw new Error('SecurityError: storage is blocked')")
}

// B98: a localStorage getter that throws, as with blocked site data, must not abort the app.
func TestStoredPanelsSurvivesABlockedStorageGetter(t *testing.T) {
	descriptor := js.Global().Get("Object").New()
	descriptor.Set("get", throwingFunction())
	withLocalStorage(t, descriptor)
	if got := storedPanels(); got != defaultPanels() {
		t.Fatalf("storedPanels() = %+v, want defaults %+v", got, defaultPanels())
	}
	storePanels(panelState{})
}

// B98: a getItem that throws keeps every panel at its default instead of collapsing them all.
func TestStoredPanelsKeepsDefaultsWhenGetItemThrows(t *testing.T) {
	storage := js.Global().Get("Object").New()
	storage.Set("getItem", throwingFunction())
	storage.Set("setItem", throwingFunction())
	descriptor := js.Global().Get("Object").New()
	descriptor.Set("value", storage)
	withLocalStorage(t, descriptor)
	if got := storedPanels(); got != defaultPanels() {
		t.Fatalf("storedPanels() = %+v, want defaults %+v", got, defaultPanels())
	}
	storePanels(panelState{})
}
