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

// RelayFor maps software door IDs to dry-contact channels (1=peatonal, 2=vehicular BOT).
func RelayFor(doorID string) (int, error) {
	switch doorID {
	case "door_lobby_a":
		return 1, nil
	case "door_gate_v":
		return 2, nil
	default:
		return 0, errors.New("unknown door")
	}
}

func (m *Mock) Unlock(_ context.Context, doorID string, _ time.Duration) error {
	relay, err := RelayFor(doorID)
	if err != nil {
		return err
	}
	m.LastDoor = doorID
	if !m.PulseOK {
		return errors.New("controller NAK")
	}
	_ = relay
	return nil
}

func (m *Mock) State(_ context.Context, doorID string) (State, error) {
	return State{DoorID: doorID, ContactOpen: m.ContactOpen, ContactFaulted: m.ContactFaulted, LastPulseOK: m.PulseOK, Locked: !m.ContactOpen}, nil
}

func (m *Mock) Health(context.Context) error { return nil }
