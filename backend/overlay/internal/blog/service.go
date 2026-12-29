// Package blog is a standalone publication server. No Forum DB or cookies are needed.
package blog

import (
	"broka/internal/exchange"
	"broka/internal/library"
	"broka/internal/platform"
	"broka/web"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

//go:embed media.sql
var mediaSchema string

//go:embed identity.sql
var identitySchema string

//go:embed revocations.sql
var revocationsSchema string

//go:embed favicon.sql
var faviconSchema string

//go:embed extensions.sql
var extensionSchema string

//go:embed offload.sql
var offloadSchema string

//go:embed engine.sql
var engineSchema string

//go:embed runtime.sql
var runtimeSchema string

//go:embed packages.sql
var packagesSchema string

//go:embed receipt.sql
var receiptSchema string

type Config struct{ Base, Forum, Key, Endpoint, IdentityKey string }
type App struct {
	packages library.Engine
	Config
	DB      *pgxpool.Pool
	prefix  string
	tpl     *template.Template
	uploads chan struct{}
}

func Open(ctx context.Context, dsn string, c Config) (*App, error) {
	if c.IdentityKey != "" && (len(c.IdentityKey) < 32 || c.Key == c.IdentityKey) {
		return nil, errors.New("BROKA_IDENTITY_KEY needs a separate secret of at least 32 bytes")
	}
	c.Base = strings.TrimRight(c.Base, "/")
	c.Forum = strings.TrimRight(c.Forum, "/")
	if !exchange.SafeURL(c.Base) || (c.Forum != "" && !exchange.SafeURL(c.Forum)) || (c.Key != "" && (len(c.Key) < 32 || c.Forum == "")) {
		return nil, fmt.Errorf("invalid blog or forum URL or signing key")
	}
	if c.Endpoint == "" {
		c.Endpoint = c.Forum
	}
	if c.Endpoint != "" && !exchange.SafeURL(c.Endpoint) {
		return nil, fmt.Errorf("forum endpoint must be HTTPS or loopback")
	}
	u, _ := url.Parse(c.Base)
	db, e := pgxpool.New(ctx, dsn)
	if e != nil {
		return nil, e
	}
	a := &App{Config: c, DB: db, prefix: u.Path, uploads: make(chan struct{}, 3)}
	e = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(4732090);CREATE TABLE IF NOT EXISTS blog_migrations(version int PRIMARY KEY)"); e != nil {
			return e
		}
		for idx, sql := range []string{schema, mediaSchema, identitySchema, revocationsSchema, faviconSchema, extensionSchema, offloadSchema, receiptSchema, packagesSchema, runtimeSchema, engineSchema} {
			var exists bool
			if e := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM blog_migrations WHERE version=$1)", idx+1).Scan(&exists); e != nil {
				return e
			}
			if !exists {
				if _, e := tx.Exec(ctx, sql); e != nil {
					return e
				}
				if _, e := tx.Exec(ctx, "INSERT INTO blog_migrations VALUES($1)", idx+1); e != nil {
					return e
				}
			}
		}
		return nil
	})
	if e != nil {
		db.Close()
		return nil, e
	}
	a.tpl, e = PackageTemplates()
	if e != nil {
		db.Close()
		return nil, e
	}
	return a, nil
}
func (a *App) CreateAdmin(ctx context.Context, name, email, pass string) error {
	if !platform.ValidAccount(name, email) || !platform.ValidPassword(pass) {
		return errors.New("invalid owner name, email or password")
	}
	_, err := a.DB.Exec(ctx, "INSERT INTO blog_people(name,email,pass,admin) VALUES($1,lower($2),$3,true)", name, email, platform.Hash(pass))
	return err
}
func (a *App) Run(ctx context.Context) {
	if a.Key == "" && !a.federation().Ready() {
		return
	}
	t := time.NewTicker(4 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for range 10 {
				ok, e := a.Step(ctx)
				if e != nil {
					slog.Warn("blog synchronization deferred")
					break
				}
				if !ok {
					break
				}
			}
		}
	}
}

// Step leases a revision. A retry or a delayed response cannot overwrite a
// newer version of the article. Draft content never enters the payload.
func (a *App) Step(ctx context.Context) (bool, error) {
	if a.Key == "" {
		return false, nil
	}
	if !a.activeBridge(ctx) {
		return false, nil
	}
	var art exchange.Article
	var lease time.Time
	err := a.DB.QueryRow(ctx, `WITH candidate AS (
 SELECT id FROM blog_articles WHERE next_sync<=now() AND (SELECT sync AND 'bridge'=ANY(extensions) FROM blog_settings)
 ORDER BY next_sync FOR UPDATE SKIP LOCKED LIMIT 1)
 UPDATE blog_articles SET next_sync=now()+interval '1 minute' WHERE id=(SELECT id FROM candidate)
 RETURNING bridge_key,revision,slug,title,summary,NOT(discussion AND published IS NOT NULL AND published<=now()),next_sync`).Scan(&art.Key, &art.Revision, &art.Slug, &art.Title, &art.Summary, &art.Withdraw, &lease)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if art.Withdraw {
		art.Slug = ""
		art.Title = ""
		art.Summary = ""
	}
	data, _ := json.Marshal(art)
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(a.Endpoint, "/")+exchange.Path, bytes.NewReader(data))
	if err != nil {
		return true, err
	}
	exchange.Sign(req, a.Key, data)
	client := http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	var result exchange.Result
	code := "connection"
	if res != nil {
		defer res.Body.Close()
		code = fmt.Sprint(res.StatusCode)
		if e == nil && res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&result) == nil {
			_, err = a.DB.Exec(ctx, `UPDATE blog_articles SET topic=nullif($3::bigint,0),replies=$4,tries=0,synced=$2,last_error='',
    revision=revision+CASE WHEN $6 AND discussion AND published IS NOT NULL THEN 1 ELSE 0 END,
 next_sync=CASE WHEN discussion AND published IS NOT NULL THEN CASE WHEN $6 THEN published ELSE now()+interval '5 minutes' END END
    WHERE bridge_key=$1 AND revision=$2 AND next_sync=$5`, art.Key, art.Revision, result.Topic, result.Replies, lease, art.Withdraw)
			return true, err
		}
	}
	_, err = a.DB.Exec(ctx, `UPDATE blog_articles SET tries=tries+1,last_error=$3,next_sync=now()+least(3600,10*power(2,least(tries,9)))*interval '1 second' WHERE bridge_key=$1 AND revision=$2 AND next_sync=$4`, art.Key, art.Revision, code, lease)
	return true, err
}

// PackageTemplates supplies a pristine host template for the offline release validator.
func PackageTemplates() (*template.Template, error) {
	return template.New("blog").Funcs(template.FuncMap{"T": platform.Display.T, "N": platform.Display.Number, "md": platform.Markdown, "list": func(v ...any) []any { return v }, "plus": func(n int64, d int64) int64 { return n + d }}).ParseFS(web.FS, "blog/*.html", "templates/display.html", "templates/identity.html", "templates/extension.html")
}
