package main

import "encoding/json"

// panelState records which HUD panels are open. Panels default to open.
type panelState struct {
	Left   bool `json:"left"`
	Right  bool `json:"right"`
	Bottom bool `json:"bottom"`
	HUD    bool `json:"hud"`
	Boss   bool `json:"boss"`
}

const panelStorageKey = "ci-site-panels"

func defaultPanels() panelState {
	return panelState{Left: true, Right: true, Bottom: true, HUD: true, Boss: true}
}

// parsePanels reads a stored state; a missing or partial value keeps the
// defaults, and anything unreadable is ignored.
func parsePanels(raw string) panelState {
	state := defaultPanels()
	if raw == "" {
		return state
	}
	var saved struct {
		Left   *bool `json:"left"`
		Right  *bool `json:"right"`
		Bottom *bool `json:"bottom"`
		HUD    *bool `json:"hud"`
		Boss   *bool `json:"boss"`
	}
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		return state
	}
	if saved.Left != nil {
		state.Left = *saved.Left
	}
	if saved.Right != nil {
		state.Right = *saved.Right
	}
	if saved.Bottom != nil {
		state.Bottom = *saved.Bottom
	}
	if saved.HUD != nil {
		state.HUD = *saved.HUD
	}
	if saved.Boss != nil {
		state.Boss = *saved.Boss
	}
	return state
}

func encodePanels(state panelState) string {
	data, err := json.Marshal(state)
	if err != nil {
		return ""
	}
	return string(data)
}
