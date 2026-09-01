package hardwarehal

import (
	"context"
	"errors"
	"time"
)

type State struct {
	DoorID         string
	Locked         bool
	ContactOpen    bool
	ContactFaulted bool
	LastPulseOK    bool
}

type AccessHardwareDriver interface {
	Unlock(ctx context.Context, doorID string, pulse time.Duration) error
	State(ctx context.Context, doorID string) (State, error)
	Health(ctx context.Context) error
}

type Mock struct {
	PulseOK        bool
	ContactOpen    bool
	ContactFaulted bool
	LastDoor       string
}

func (m *Mock) Unlock(_ context.Context, doorID string, _ time.Duration) error {
	m.LastDoor = doorID
	if !m.PulseOK {
		return errors.New("controller NAK")
	}
	return nil
}

func (m *Mock) State(_ context.Context, doorID string) (State, error) {
	return State{DoorID: doorID, ContactOpen: m.ContactOpen, ContactFaulted: m.ContactFaulted, LastPulseOK: m.PulseOK, Locked: !m.ContactOpen}, nil
}

func (m *Mock) Health(context.Context) error { return nil }
