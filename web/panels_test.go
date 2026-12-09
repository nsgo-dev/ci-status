package main

import (
	"strings"
	"testing"
)

func TestPanelsBossDefaultsAndPersists(t *testing.T) {
	if !parsePanels("").Boss {
		t.Fatal("missing state should open the boss banner")
	}
	if parsePanels(`{"boss":false}`).Boss {
		t.Fatal("stored closed state should fold the banner")
	}
	if !parsePanels(`{"boss":true}`).Boss {
		t.Fatal("stored open state should show the banner")
	}
	encoded := encodePanels(panelState{Boss: false})
	if !strings.Contains(encoded, `"boss":false`) {
		t.Fatalf("encoded state = %s", encoded)
	}
}
