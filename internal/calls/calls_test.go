package calls

import "testing"

func TestRingAndAnswer(t *testing.T) {
	s := New()
	c := s.Ring("coquimbo", "tok", "Unidad 12")
	if c.Status != "ringing" {
		t.Fatal(c)
	}
	got, err := s.Get(c.ID)
	if err != nil || got.UnitToken != "tok" {
		t.Fatal(err, got)
	}
	got, err = s.Set(c.ID, "answered")
	if err != nil || got.Status != "answered" {
		t.Fatal(err, got)
	}
	if len(s.Ringing()) != 0 {
		t.Fatal("still ringing")
	}
}
