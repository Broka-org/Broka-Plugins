// Package bridge implements external plugins, delivered through a durable outbox.
package bridge

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Plugin struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	URL    string `json:"url"`
	Secret string `json:"secret"`
	Chat   string `json:"chat"`
}
type Worker struct {
	Digest  func(context.Context, string, string) error
	Push    PushConfig
	db      *pgxpool.Pool
	plugins map[string]Plugin
	base    string
	client  *http.Client
}
type Event struct {
	ID     int64  `json:"id"`
	Event  string `json:"event"`
	Topic  int64  `json:"topic_id"`
	Post   int64  `json:"post_id"`
	Title  string `json:"title"`
	Author string `json:"author"`
	Link   string `json:"url"`
	Body   string `json:"body"`
}

func New(ctx context.Context, db *pgxpool.Pool, base, file string) (*Worker, error) {
	w := &Worker{db: db, base: base, plugins: map[string]Plugin{}, client: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if file == "" {
		return w, nil
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var list []Plugin
	if err = json.Unmarshal(b, &list); err != nil {
		return nil, err
	}
	for _, p := range list {
		if len(p.Name) < 1 || len(p.Name) > 60 || w.plugins[p.Name].Name != "" {
			return nil, fmt.Errorf("plugin needs a unique name")
		}
		switch p.Kind {
		case "telegram":
			if p.Chat == "" || p.Secret == "" {
				return nil, fmt.Errorf("telegram needs chat and secret")
			}
			p.URL = "https://api.telegram.org/bot" + p.Secret + "/sendMessage"
		case "webhook":
			if len(p.Secret) < 32 {
				return nil, fmt.Errorf("webhook secret needs 32 bytes")
			}
		case "discord":
		default:
			return nil, fmt.Errorf("unknown adapter %s", p.Kind)
		}
		u, e := url.Parse(p.URL)
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return nil, fmt.Errorf("plugin needs an HTTPS endpoint")
		}
		if _, err = db.Exec(ctx, `INSERT INTO integrations(name,kind) VALUES($1,$2) ON CONFLICT(name) DO UPDATE SET kind=excluded.kind,enabled=integrations.enabled AND integrations.kind=excluded.kind`, p.Name, p.Kind); err != nil {
			return nil, err
		}
		w.plugins[p.Name] = p
	}
	return w, nil
}
func (w *Worker) Run(ctx context.Context) {
	if w.Digest != nil {
		go w.digestLoop(ctx)
	}
	if w.Push.Public != "" {
		go w.pushLoop(ctx)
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
			if _, e := w.db.Exec(ctx, "DELETE FROM challenges WHERE expires<now();DELETE FROM email_checks WHERE expires<now();DELETE FROM signin_states WHERE expires<now();DELETE FROM limits WHERE expires<now();DELETE FROM resets WHERE expires<now();DELETE FROM sessions WHERE expires<now();DELETE FROM deliveries WHERE state IN ('sent','skipped') AND due<now()-interval '30 days'"); e != nil {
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
			if len(w.plugins) == 0 {
				continue
			}
			for i := 0; i < 20; i++ {
				ok, err := w.Step(ctx)
				if err != nil {
					slog.Error("outbox", "err", err)
					break
				}
				if !ok {
					break
				}
			}
		}
	}
}

// Step leases one row. A crash can cause redelivery, so receivers deduplicate by ID.
func (w *Worker) Step(ctx context.Context) (bool, error) {
	names := []string{}
	for k := range w.plugins {
		names = append(names, k)
	}
	var ev Event
	var name string
	var attempts int
	var public bool
	rows, err := w.db.Query(ctx, `WITH job AS (
 UPDATE deliveries d SET due=now()+interval '60 seconds',attempts=attempts+1 WHERE id=(
 SELECT x.id FROM deliveries x JOIN integrations i ON i.name=x.plugin
 WHERE x.state='queued' AND x.due<=now() AND i.enabled AND x.plugin=ANY($1) AND (SELECT 'integrations'=ANY(extensions) FROM config)
 ORDER BY x.due,x.id FOR UPDATE OF x SKIP LOCKED LIMIT 1) RETURNING *)
 SELECT j.id,j.plugin,j.attempts,j.event,p.id,t.id,t.title,p.body,u.name,NOT p.hidden AND NOT t.hidden AND c.id IN(SELECT id FROM public_categories)
 FROM job j JOIN posts p ON p.id=j.pid JOIN topics t ON t.id=p.tid JOIN categories c ON c.id=t.cid JOIN users u ON u.id=p.uid`, names)
	if err != nil {
		return false, err
	}
	if !rows.Next() {
		rows.Close()
		return false, rows.Err()
	}
	err = rows.Scan(&ev.ID, &name, &attempts, &ev.Event, &ev.Post, &ev.Topic, &ev.Title, &ev.Body, &ev.Author, &public)
	rows.Close()
	if err != nil {
		return false, err
	}
	ev.Link = fmt.Sprintf("%s/p/%d", w.base, ev.Post)
	state, detail := "skipped", ""
	if public {
		detail = w.send(ctx, w.plugins[name], ev)
		state = "sent"
		if detail != "" {
			state = "queued"
			if attempts >= 7 {
				state = "failed"
			}
		}
	}
	_, err = w.db.Exec(ctx, "UPDATE deliveries SET state=$2,error=$3,due=now()+$4::int*interval '1 second' WHERE id=$1 AND attempts=$5", ev.ID, state, detail, 5<<min(attempts, 10), attempts)
	return true, err
}
func (w *Worker) send(ctx context.Context, p Plugin, e Event) string {
	var v any = e
	content := e.Title + "\n" + e.Author + "\n" + e.Link
	switch p.Kind {
	case "telegram":
		v = map[string]string{"chat_id": p.Chat, "text": content}
	case "discord":
		v = map[string]any{"content": content, "allowed_mentions": map[string]any{"parse": []string{}}}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "encoding"
	}
	req, err := http.NewRequestWithContext(ctx, "POST", p.URL, bytes.NewReader(b))
	if err != nil {
		return "request"
	}
	req.Header.Set("Content-Type", "application/json")
	if p.Kind == "webhook" {
		now := fmt.Sprint(time.Now().Unix())
		mac := hmac.New(sha256.New, []byte(p.Secret))
		io.WriteString(mac, now+".")
		mac.Write(b)
		req.Header.Set("X-Broka-Timestamp", now)
		req.Header.Set("X-Broka-Signature", fmt.Sprintf("sha256=%x", mac.Sum(nil)))
	}
	res, err := w.client.Do(req)
	if err != nil {
		return "network"
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return ""
	}
	return strings.TrimSpace(fmt.Sprintf("HTTP %d", res.StatusCode))
}

func (w *Worker) RunExtensions(ctx context.Context) {
	if w.Push.Public != "" {
		go w.pushLoop(ctx)
	}
	if len(w.plugins) == 0 {
		return
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			for range 20 {
				if ok, e := w.Step(ctx); e != nil || !ok {
					break
				}
			}
		}
	}
}
