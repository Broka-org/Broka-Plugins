// Command blog runs Broka Blog as an independent PostgreSQL application.
package main

import (
	"broka/internal/blog"
	"broka/internal/library"
	"broka/internal/platform"
	"broka/internal/socket"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if e := run(); e != nil {
		log.Fatal(e)
	}
}
func env(k, v string) string {
	if val := os.Getenv(k); val != "" {
		return val
	}
	return v
}
func run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if e := platform.LoadPacks(os.Getenv("BROKA_LANG_DIR")); e != nil {
		return e
	}
	action := "serve"
	if len(os.Args) > 1 {
		action = os.Args[1]
	}
	switch action {
	case "packages", "migrate", "admin", "serve", "worker":
	default:
		return errors.New("unknown command")
	}
	dsn := env("BROKA_BLOG_DSN", os.Getenv("DATABASE_URL"))
	if dsn == "" {
		return errors.New("set BROKA_BLOG_DSN")
	}
	a, e := blog.Open(ctx, dsn, blog.Config{Base: env("BROKA_BLOG_URL", "http://localhost:3001"), Forum: os.Getenv("BROKA_FORUM_URL"), Key: os.Getenv("BROKA_SYNC_KEY"), IdentityKey: os.Getenv("BROKA_IDENTITY_KEY"), Endpoint: os.Getenv("BROKA_FORUM_ENDPOINT")})
	if e != nil {
		return e
	}
	defer a.DB.Close()
	switch action {
	case "packages":
		t, e := blog.PackageTemplates()
		if e != nil {
			return e
		}
		return (library.Panel{DB: a.DB, Blog: true, Templates: t, Admin: true}).Operate(ctx, os.Args[2:])
	case "migrate":
		return nil
	case "admin":
		if os.Getenv("BROKA_BOOTSTRAP") == "1" {
			conn, e := a.DB.Acquire(ctx)
			if e != nil {
				return e
			}
			defer conn.Release()
			tx, e := conn.Begin(ctx)
			if e != nil {
				return e
			}
			defer tx.Rollback(context.Background())
			if _, e = tx.Exec(ctx, "LOCK TABLE blog_people IN EXCLUSIVE MODE"); e != nil {
				return e
			}
			name, mail, pass := os.Getenv("BROKA_NAME"), os.Getenv("BROKA_EMAIL"), os.Getenv("BROKA_PASSWORD")
			if !platform.ValidAccount(name, mail) || !platform.ValidPassword(pass) {
				return fmt.Errorf("invalid account")
			}
			tag, e := tx.Exec(ctx, "INSERT INTO blog_people(name,email,pass,admin) SELECT $1,lower($2),$3,true WHERE NOT EXISTS (SELECT FROM blog_people)", name, mail, platform.Hash(pass))
			if e != nil || tag.RowsAffected() != 1 {
				return fmt.Errorf("use an empty database")
			}
			var uid int64
			if e = tx.QueryRow(ctx, "SELECT id FROM blog_people LIMIT 1").Scan(&uid); e != nil {
				return e
			}
			if e = a.SetupPackages(ctx, tx, uid); e != nil {
				return e
			}
			return tx.Commit(ctx)
		}

		return a.CreateAdmin(ctx, env("BROKA_NAME", "Editorial"), os.Getenv("BROKA_EMAIL"), os.Getenv("BROKA_PASSWORD"))
	case "worker":
		a.Run(ctx)
		return nil
	case "serve":
	default:
		return errors.New("choose serve, migrate, admin or worker")
	}
	if os.Getenv("BROKA_WORKER") != "off" {
		go a.Run(ctx)
	}
	s := &http.Server{Addr: env("LISTEN", ":3001"), Handler: a.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 75 * time.Second, IdleTimeout: 60 * time.Second}
	return socket.Serve(ctx, s)
}
