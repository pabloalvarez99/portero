package kitcheck

import (
	"os"
	"path/filepath"
	"strings"
)

// RequiredPhrases must appear in the shipped Spanish kit (README + EMPIEZA-AQUI).
func RequiredPhrases() []string {
	return []string{
		"no está en producción",
		"comité",
		"residente",
		"visitante",
		"electricista",
		"compose",
		"healthz",
		"operator@site.local",
		"placa",
		"pase",
		"peatonal",
		"vehicular",
		"relé",
		"BOT",
		"fotocélulas",
		"30 días",
		"Coquimbo",
		"2.900",
		"conserje",
		"incendio",
	}
}

func RepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for i := 0; i < 8; i++ {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		dir = filepath.Dir(dir)
	}
	return os.Getwd()
}

func KitText() (string, error) {
	root, err := RepoRoot()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, rel := range []string{"README.md", filepath.Join("docs", "EMPIEZA-AQUI.md")} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			return "", err
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	return strings.ToLower(b.String()), nil
}

func MissingPhrases() ([]string, error) {
	text, err := KitText()
	if err != nil {
		return nil, err
	}
	var miss []string
	for _, p := range RequiredPhrases() {
		if !strings.Contains(text, strings.ToLower(p)) {
			miss = append(miss, p)
		}
	}
	return miss, nil
}
