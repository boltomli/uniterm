package session

import (
	"strings"
	"testing"
)

// Regression (2026-12-12 audit F-7d3ffd8605 / F-1891c98281 / F-6e2c59c929 /
// F-788caa935a): a remote-controlled tree must not make a walk run forever.
func TestWalkBudgetBounds(t *testing.T) {
	b := &walkBudget{}
	if err := b.spend(maxRemoteWalkEntries); err != nil {
		t.Fatalf("spending the whole budget failed: %v", err)
	}
	err := b.spend(1)
	if err == nil {
		t.Fatal("walk budget accepted an entry past the limit")
	}
	if !strings.Contains(err.Error(), "too large") {
		t.Fatalf("unexpected error text: %v", err)
	}

	if err := checkWalkDepth(maxRemoteWalkDepth); err != nil {
		t.Fatalf("depth at the limit rejected: %v", err)
	}
	if err := checkWalkDepth(maxRemoteWalkDepth + 1); err == nil {
		t.Fatal("depth past the limit accepted")
	}

	// Listing names that are not plain components are refused before they are
	// joined onto the walked directory (they would re-walk it).
	for _, name := range []string{"x/..", "../x", ".", "..", "", `a\b`, "c:"} {
		if err := checkWalkChildName(name); err == nil {
			t.Errorf("checkWalkChildName(%q) accepted a non-component name", name)
		}
	}
	for _, name := range []string{"file.txt", "sub dir", "a-b_c.tar.gz"} {
		if err := checkWalkChildName(name); err != nil {
			t.Errorf("checkWalkChildName(%q) rejected a normal name: %v", name, err)
		}
	}
}
