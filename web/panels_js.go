//go:build js && wasm

package main

import "syscall/js"

// localStorage returns window.localStorage, or false where it is missing or blocked. The property is read through Reflect.get with Call, because syscall/js turns an exception thrown by a Call into a Go panic that recover catches, while a throwing getter read by Value.Get unwinds through WebAssembly and aborts the app.
func localStorage() (js.Value, bool) {
	global := js.Global()
	storage := global.Get("Reflect").Call("get", global, "localStorage")
	if storage.IsUndefined() || storage.IsNull() {
		return js.Value{}, false
	}
	return storage, true
}

// storedPanels reads the panel state from localStorage; storage that is missing or blocked leaves the defaults in place.
func storedPanels() (state panelState) {
	state = defaultPanels()
	defer func() {
		if recover() != nil {
			state = defaultPanels()
		}
	}()
	storage, ok := localStorage()
	if !ok {
		return state
	}
	raw := storage.Call("getItem", panelStorageKey)
	if raw.IsNull() || raw.IsUndefined() {
		return state
	}
	return parsePanels(raw.String())
}

func storePanels(state panelState) {
	defer func() { _ = recover() }()
	storage, ok := localStorage()
	if !ok {
		return
	}
	storage.Call("setItem", panelStorageKey, encodePanels(state))
}
