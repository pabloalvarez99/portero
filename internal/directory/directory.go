package directory

import (
	"strings"
	"unicode"
)

type Entry struct {
	UnitToken string `json:"unit_token"`
	Label     string `json:"label"`
}

func PublicLabel(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.Contains(s, "@") || looksPhone(s) {
		return "Unidad"
	}
	return s
}

func looksPhone(s string) bool {
	n := 0
	for _, r := range s {
		if unicode.IsDigit(r) {
			n++
		}
	}
	return n >= 8
}

func FromRow(token, label string) Entry {
	return Entry{UnitToken: token, Label: PublicLabel(label)}
}
