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

func TestACallBeingOpenedIsStillListed(t *testing.T) {
	s := New()
	c := s.Ring("lab", "tok", "Unidad 12")
	if _, err := s.Take(c.ID); err != nil {
		t.Fatal(err)
	}
	if l := s.Ringing(); len(l) != 1 || l[0].Status != "opening" {
		t.Fatalf("another resident would read that there is no visit: %v", l)
	}
}
