package replay

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func open(t *testing.T, ttl time.Duration) *Ledger {
	t.Helper()
	l, err := Open(filepath.Join(t.TempDir(), "jti.db"), ttl)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func TestConsumeProtocol(t *testing.T) {
	ctx := context.Background()
	l := open(t, 8*time.Second)
	if err := l.Tentative(ctx, "a", 1, false); err != nil {
		t.Fatal(err)
	}
	if err := l.Tentative(ctx, "a", 1, false); err != ErrReplay {
		t.Fatalf("want replay, got %v", err)
	}
	if err := l.Rollback(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if err := l.Tentative(ctx, "a", 1, false); err != nil {
		t.Fatal(err)
	}
	if err := l.Commit(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if err := l.Tentative(ctx, "a", 1, false); err != ErrReplay {
		t.Fatalf("consumed: %v", err)
	}
}

func TestPendingTTLHealthyContactAllowsRetry(t *testing.T) {
	ctx := context.Background()
	l := open(t, 50*time.Millisecond)
	if err := l.Tentative(ctx, "ttl", 1, false); err != nil {
		t.Fatal(err)
	}
	time.Sleep(80 * time.Millisecond)
	l.GC(ctx, time.Now())
	if err := l.Tentative(ctx, "ttl", 1, false); err != nil {
		t.Fatalf("gc should allow retry: %v", err)
	}
}

func TestFaultedPendingNotGC(t *testing.T) {
	ctx := context.Background()
	l := open(t, 50*time.Millisecond)
	if err := l.Tentative(ctx, "f", 1, true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(80 * time.Millisecond)
	l.GC(ctx, time.Now())
	if err := l.Tentative(ctx, "f", 1, true); err != ErrReplay {
		t.Fatalf("faulted pending must not gc: %v", err)
	}
}
