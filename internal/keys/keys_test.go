package keys

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKeySurvivesRestart(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "qr.pem")
	t.Setenv("KEY_PATH", p)
	if _, err := Load(); err == nil {
		t.Fatal("Load must fail before the key exists")
	}
	a, err := LoadOrGenerate()
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadOrGenerate()
	if err != nil || !a.Equal(b) {
		t.Fatalf("second start changed the key: %v", err)
	}
	st, err := os.Stat(p)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("private key mode: %v %v", st, err)
	}
}

func TestDamagedKeyIsNotReplaced(t *testing.T) {
	p := filepath.Join(t.TempDir(), "qr.pem")
	t.Setenv("KEY_PATH", p)
	if err := os.WriteFile(p, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrGenerate(); err == nil {
		t.Fatal("want an error")
	}
	if raw, _ := os.ReadFile(p); string(raw) != "damaged" {
		t.Fatal("the file was overwritten")
	}
}

func TestMissingPathIsAnError(t *testing.T) {
	t.Setenv("KEY_PATH", "")
	if _, err := LoadOrGenerate(); err == nil {
		t.Fatal("want an error")
	}
}
