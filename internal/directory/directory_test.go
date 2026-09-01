package directory

import "testing"

func TestPublicLabelStripsPII(t *testing.T) {
	if PublicLabel("ada@example.com") != "Unidad" {
		t.Fatal("email")
	}
	if PublicLabel("+56912345678") != "Unidad" {
		t.Fatal("phone")
	}
	if PublicLabel("Unidad") != "Unidad" {
		t.Fatal("ok")
	}
}

func TestEntryJSONShape(t *testing.T) {
	e := FromRow("11111111-1111-1111-1111-111111111111", "Torre A · 12xx")
	if e.UnitToken == "" || e.Label == "" {
		t.Fatal(e)
	}
}
