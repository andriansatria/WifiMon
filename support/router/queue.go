package router

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// Guard passes reads through and turns every write into a logged no-op unless Write is true.
type Guard struct {
	Driver
	Write bool
}

func (g Guard) SetSSIDEnabled(ctx context.Context, slot int, enabled bool) error {
	if !g.Write {
		slog.InfoContext(ctx, "router dry-run: would set SSID enable", "slot", slot, "enabled", enabled)
		return ErrDryRun
	}
	return g.Driver.SetSSIDEnabled(ctx, slot, enabled)
}

func (g Guard) Block(ctx context.Context, mac, label string) error {
	if !g.Write {
		slog.InfoContext(ctx, "router dry-run: would block MAC", "mac", mac)
		return ErrDryRun
	}
	return g.Driver.Block(ctx, mac, label)
}

func (g Guard) Unblock(ctx context.Context, mac string) error {
	if !g.Write {
		slog.InfoContext(ctx, "router dry-run: would unblock MAC", "mac", mac)
		return ErrDryRun
	}
	return g.Driver.Unblock(ctx, mac)
}

// Queue runs modem work one session at a time: login, the work, then always logout.
// After the modem reports another admin session it backs off instead of retrying...
type Queue struct {
	driver  Driver
	write   bool
	backoff time.Duration

	mu          sync.Mutex
	pausedUntil time.Time
	lastErr     error
	lastSession time.Time
	now         func() time.Time
}

// NewQueue returns a queue over d; writes reach the modem only when write is true,
// and a busy modem pauses the queue for backoff.
func NewQueue(d Driver, write bool, backoff time.Duration) *Queue {
	return &Queue{driver: d, write: write, backoff: backoff, now: time.Now}
}

// Writes reports whether writes reach the modem.
func (q *Queue) Writes() bool { return q.write }

// Driver returns the underlying driver, for tests and diagnostics.
func (q *Queue) Driver() Driver { return q.driver }

// Do opens one modem session, runs fn with a guarded driver and logs out.
func (q *Queue) Do(ctx context.Context, fn func(Driver) error) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if now := q.now(); now.Before(q.pausedUntil) {
		return fmt.Errorf("%w (paused until %s)", ErrBusy, q.pausedUntil.Format(time.TimeOnly))
	}

	if err := q.driver.Login(ctx); err != nil {
		if errors.Is(err, ErrBusy) {
			q.pausedUntil = q.now().Add(q.backoff)
		}
		q.lastErr = err
		return err
	}
	q.lastSession = q.now()

	workErr := fn(Guard{Driver: q.driver, Write: q.write})

	logoutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := q.driver.Logout(logoutCtx); err != nil {
		slog.WarnContext(ctx, "router logout failed", "error", err)
	}

	q.lastErr = workErr
	return workErr
}

// Status is a snapshot for the dashboard.
type Status struct {
	LastSession time.Time
	PausedUntil time.Time
	LastError   string
	Writes      bool
}

// Status returns the queue's last session, pause and error for the dashboard.
func (q *Queue) Status() Status {
	q.mu.Lock()
	defer q.mu.Unlock()

	s := Status{LastSession: q.lastSession, PausedUntil: q.pausedUntil, Writes: q.write}
	if q.lastErr != nil {
		s.LastError = q.lastErr.Error()
	}
	return s
}
