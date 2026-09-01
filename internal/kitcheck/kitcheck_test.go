package kitcheck

import "testing"

func TestShippedKitHasRequiredPhrases(t *testing.T) {
	miss, err := MissingPhrases()
	if err != nil {
		t.Fatal(err)
	}
	if len(miss) > 0 {
		t.Fatalf("kit incompleto, faltan: %v", miss)
	}
}
