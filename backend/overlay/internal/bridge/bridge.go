// Package bridge handles mail delivery and forum maintenance.
package bridge

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Worker struct {
	Push   PushConfig
	client *http.Client
	Digest func(context.Context, string, string) error
	db     *pgxpool.Pool
	base   string
}

func New(db *pgxpool.Pool, base string) *Worker {
	return &Worker{db: db, base: base, client: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (w *Worker) Run(ctx context.Context) {
	if w.Digest != nil {
		go w.digestLoop(ctx)
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	clean := time.NewTicker(5 * time.Minute)
	defer clean.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-clean.C:
			if _, e := w.db.Exec(ctx, "DELETE FROM challenges WHERE expires<now();DELETE FROM email_checks WHERE expires<now();DELETE FROM signin_states WHERE expires<now();DELETE FROM limits WHERE expires<now();DELETE FROM ai_meter WHERE day<current_date-30;DELETE FROM resets WHERE expires<now();DELETE FROM sessions WHERE expires<now();DELETE FROM deliveries WHERE state IN ('sent','skipped') AND due<now()-interval '30 days'"); e != nil {
				slog.Error("cleanup", "err", e)
			}
		case <-tick.C:
			if _, err := w.db.Exec(ctx, "SELECT fold_views()"); err != nil && ctx.Err() == nil {
				slog.Error("view flush", "err", err)
			}
			for range 16 {
				var more bool
				if err := w.db.QueryRow(ctx, "SELECT next_notifications()").Scan(&more); err != nil {
					if ctx.Err() == nil {
						slog.Error("notifications", "err", err)
					}
					break
				}
				if !more {
					break
				}
			}
		}
	}
}

func (w *Worker) RunExtensions(ctx context.Context) {
	if w.Push.Public != "" {
		w.pushLoop(ctx)
	}
}
