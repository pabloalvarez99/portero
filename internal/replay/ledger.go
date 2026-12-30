package replay

import (
	"context"
	"database/sql"
	"errors"
	"time"

	_ "modernc.org/sqlite"

	"github.com/portero/portero/internal/gate"
)

var (
	ErrReplay   = errors.New("jti consumed or pending")
	ErrNotFound = errors.New("jti missing")
)

type Ledger struct {
	DB         *sql.DB
	PendingTTL time.Duration
}

func (l *Ledger) Close() error { return l.DB.Close() }

func Open(path string, ttl time.Duration) (*Ledger, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// One connection: with two, a write that finds the file busy fails, and a pass already
	// used could stay unmarked.
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS jti (
		jti TEXT PRIMARY KEY,
		uses INT NOT NULL DEFAULT 0,
		mu INT NOT NULL,
		state TEXT NOT NULL,
		pending_until INTEGER,
		contact_faulted INT NOT NULL DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS revoked (jti TEXT PRIMARY KEY, exp INTEGER NOT NULL)`)
	if err != nil {
		return nil, err
	}
	return &Ledger{DB: db, PendingTTL: ttl}, nil
}

func (l *Ledger) GC(ctx context.Context, now time.Time) {
	_, _ = l.DB.ExecContext(ctx, `DELETE FROM jti WHERE state='pending' AND contact_faulted=0 AND pending_until < ?`, now.UnixMilli())
}

func (l *Ledger) Tentative(ctx context.Context, jti string, mu int, faulted bool) error {
	now := time.Now()
	l.GC(ctx, now)
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var uses int
	var state string
	err = tx.QueryRowContext(ctx, `SELECT uses, state FROM jti WHERE jti=?`, jti).Scan(&uses, &state)
	if err == nil {
		if state == "consumed" || (state == "pending" && uses >= 0) {
			return ErrReplay
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	until := now.Add(l.PendingTTL).UnixMilli()
	cf := 0
	if faulted {
		cf = 1
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO jti(jti,uses,mu,state,pending_until,contact_faulted)
		VALUES(?,?,?,'pending',?,?)
		ON CONFLICT(jti) DO UPDATE SET state='pending', pending_until=excluded.pending_until`,
		jti, 0, mu, until, cf)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (l *Ledger) Commit(ctx context.Context, jti string) error {
	res, err := l.DB.ExecContext(ctx, `UPDATE jti SET uses=uses+1, state='consumed', pending_until=NULL WHERE jti=? AND state='pending'`, jti)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (l *Ledger) Rollback(ctx context.Context, jti string) error {
	_, err := l.DB.ExecContext(ctx, `DELETE FROM jti WHERE jti=? AND state='pending'`, jti)
	return err
}

// Revoke saves revoked passes on disk, so a restart does not make them valid again.
func (l *Ledger) Revoke(ctx context.Context, list []gate.Revocation) error {
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range list {
		if _, err := tx.ExecContext(ctx, `INSERT INTO revoked(jti,exp) VALUES(?,?) ON CONFLICT(jti) DO NOTHING`, r.JTI, r.Exp); err != nil {
			return err
		}
	}
	// A pass that expired a day ago is refused by its own date.
	if _, err := tx.ExecContext(ctx, `DELETE FROM revoked WHERE exp < ?`, time.Now().Add(-24*time.Hour).Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

func (l *Ledger) Revoked(ctx context.Context, jti string) (bool, error) {
	var n int
	err := l.DB.QueryRowContext(ctx, `SELECT count(*) FROM revoked WHERE jti=?`, jti).Scan(&n)
	return n > 0, err
}
