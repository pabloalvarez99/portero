package hardwarehal

import (
	"context"
	"testing"
	"time"
)

func TestRelayFor(t *testing.T) {
	r, err := RelayFor("door_lobby_a")
	if err != nil || r != 1 {
		t.Fatalf("lobby relay=%d err=%v", r, err)
	}
	r, err = RelayFor("door_gate_v")
	if err != nil || r != 2 {
		t.Fatalf("gate relay=%d err=%v", r, err)
	}
	if _, err := RelayFor("door_unknown"); err == nil {
		t.Fatal("expected unknown door")
	}
}

func TestMockUnlockKnownDoors(t *testing.T) {
	m := &Mock{PulseOK: true}
	if err := m.Unlock(context.Background(), "door_gate_v", time.Second); err != nil {
		t.Fatal(err)
	}
	if m.LastDoor != "door_gate_v" {
		t.Fatalf("last=%s", m.LastDoor)
	}
}
