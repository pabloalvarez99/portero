package replay

import (
	"context"
	"database/sql"
	"errors"
	"time"

	_ "modernc.org/sqlite"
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
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS jti (
		jti TEXT PRIMARY KEY,
		uses INT NOT NULL DEFAULT 0,
		mu INT NOT NULL,
		state TEXT NOT NULL,
		pending_until INTEGER,
		contact_faulted INT NOT NULL DEFAULT 0
	)`)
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


