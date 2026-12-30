package calls

import (
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("call not found")
	ErrClosed   = errors.New("call is not ringing")
)

type Call struct {
	ID        string    `json:"id"`
	SiteSlug  string    `json:"site_slug"`
	UnitToken string    `json:"unit_token"`
	Label     string    `json:"label"`
	Status    string    `json:"status"` // ringing, opening, answered, unknown, declined, expired
	CreatedAt time.Time `json:"created_at"`
}

type Store struct {
	mu sync.Mutex
	m  map[string]Call
}

func New() *Store { return &Store{m: map[string]Call{}} }

func (s *Store) Ring(site, token, label string) Call {
	c := Call{
		ID: uuid.NewString(), SiteSlug: site, UnitToken: token, Label: label,
		Status: "ringing", CreatedAt: time.Now(),
	}
	s.mu.Lock()
	s.m[c.ID] = c
	s.mu.Unlock()
	return c
}

func (s *Store) Get(id string) (Call, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.m[id]
	if !ok {
		return Call{}, ErrNotFound
	}
	if c.Status == "ringing" && time.Since(c.CreatedAt) > 90*time.Second {
		c.Status = "expired"
		s.m[id] = c
	}
	return c, nil
}

// Take moves a ringing call to "opening". Of two requests at once only one gets it,
// so one visit does not open the door twice.
func (s *Store) Take(id string) (Call, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.m[id]
	if !ok {
		return Call{}, ErrNotFound
	}
	if c.Status != "ringing" || time.Since(c.CreatedAt) > 90*time.Second {
		return c, ErrClosed
	}
	c.Status = "opening"
	s.m[id] = c
	return c, nil
}

func (s *Store) Set(id, status string) (Call, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.m[id]
	if !ok {
		return Call{}, ErrNotFound
	}
	c.Status = status
	s.m[id] = c
	return c, nil
}

// Ringing also lists the calls that somebody is opening, so that another resident does
// not read "no calls" or "answered" in between.
func (s *Store) Ringing() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Call
	now := time.Now()
	for id, c := range s.m {
		if c.Status == "ringing" && now.Sub(c.CreatedAt) > 90*time.Second {
			c.Status = "expired"
			s.m[id] = c
			continue
		}
		if c.Status == "ringing" || c.Status == "opening" {
			out = append(out, c)
		}
	}
	return out
}
