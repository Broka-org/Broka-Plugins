package main

import (
	"broka/internal/library"
	"broka/internal/socket"
	"context"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"broka/internal/bridge"
	"broka/internal/forum"
	"broka/internal/platform"
	"broka/internal/store"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func env(k, v string) string {
	if s := os.Getenv(k); s != "" {
		return s
	}
	return v
}
func run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := platform.LoadPacks(os.Getenv("BROKA_LANG_DIR")); err != nil {
		return err
	}
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "packages", "admin", "bot", "migrate", "push-keys", "reset", "serve", "worker":
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
	if cmd == "push-keys" {
		priv, pub, e := webpush.GenerateVAPIDKeys()
		if e != nil {
			return e
		}
		fmt.Printf("BROKA_PUSH_PUBLIC=%s\nBROKA_PUSH_PRIVATE=%s\n", pub, priv)
		return nil
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("DATABASE_URL required")
	}
	db, err := store.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	switch cmd {
	case "packages":
		return (library.Panel{DB: db, Templates: forum.PackageTemplates(), Admin: true}).Operate(ctx, os.Args[2:])
	case "migrate":
		return nil
	case "admin", "reset":
		if os.Getenv("BROKA_BOOTSTRAP") == "1" {
			conn, e := db.Acquire(ctx)
			if e != nil {
				return e
			}
			defer conn.Release()
			tx, e := conn.Begin(ctx)
			if e != nil {
				return e
			}
			defer tx.Rollback(context.Background())
			if _, e = tx.Exec(ctx, "LOCK TABLE users IN EXCLUSIVE MODE"); e != nil {
				return e
			}
			name, mail, pass := os.Getenv("BROKA_NAME"), os.Getenv("BROKA_EMAIL"), os.Getenv("BROKA_PASSWORD")
			if !platform.ValidAccount(name, mail) || !platform.ValidPassword(pass) {
				return fmt.Errorf("invalid account")
			}
			tag, e := tx.Exec(ctx, "INSERT INTO users(name,email,pass,role) SELECT $1,lower($2),$3,'admin' WHERE NOT EXISTS (SELECT FROM users)", name, mail, platform.Hash(pass))
			if e != nil || tag.RowsAffected() != 1 {
				return fmt.Errorf("use an empty database")
			}
			var uid int64
			if e = tx.QueryRow(ctx, "SELECT id FROM users LIMIT 1").Scan(&uid); e != nil {
				return e
			}
			if e = forum.SetupPackages(ctx, tx, uid); e != nil {
				return e
			}
			return tx.Commit(ctx)
		}

		email := strings.ToLower(os.Getenv("BROKA_EMAIL"))
		pass := os.Getenv("BROKA_PASSWORD")
		name := env("BROKA_NAME", "مدیر بروکا")
		if !forum.ValidAccount(name, email) || !forum.ValidPassword(pass) {
			return fmt.Errorf("set BROKA_EMAIL and BROKA_PASSWORD (10+ characters), optional BROKA_NAME")
		}
		hash := forum.Hash(pass)
		if cmd == "admin" {
			_, err = db.Exec(ctx, "INSERT INTO users(name,email,pass,role) VALUES($1,$2,$3,'admin')", name, email, hash)
			return err
		}
		return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			var id int64
			if err := tx.QueryRow(ctx, "UPDATE users SET pass=$2,listed=true WHERE lower(email)=$1 AND role<>'bot' RETURNING id", email, hash).Scan(&id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "DELETE FROM resets WHERE uid=$1", id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "DELETE FROM challenges WHERE uid=$1", id); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "DELETE FROM sessions WHERE uid=$1", id)
			return err
		})
	case "bot":
		var id int64
		err = db.QueryRow(ctx, "INSERT INTO users(name,role) VALUES($1,'bot') RETURNING id", env("BROKA_NAME", "Broka Bot")).Scan(&id)
		if err == nil {
			fmt.Println("BROKA_BOT_ID=" + fmt.Sprint(id))
		}
		return err
	case "serve", "worker":
	}
	base := strings.TrimRight(env("BASE_URL", "http://localhost:3000"), "/")
	u, e := url.Parse(base)
	if e != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("BASE_URL must be an HTTP(S) origin")
	}
	worker := bridge.New(db, base)
	worker.Push = bridge.PushConfig{Public: os.Getenv("BROKA_PUSH_PUBLIC"), Private: os.Getenv("BROKA_PUSH_PRIVATE"), Contact: os.Getenv("BROKA_PUSH_CONTACT")}
	if worker.Push.Public != "" && (worker.Push.Private == "" || worker.Push.Contact == "" || u.Scheme != "https") {
		return fmt.Errorf("push needs HTTPS, VAPID keys and contact")
	}
	var mailer forum.Mailer
	if addr := os.Getenv("BROKA_SMTP_ADDR"); addr != "" {
		if u.Scheme != "https" {
			return fmt.Errorf("SMTP recovery needs an HTTPS BASE_URL")
		}
		smtp := bridge.SMTP{Address: addr, Username: os.Getenv("BROKA_SMTP_USER"), Password: os.Getenv("BROKA_SMTP_PASSWORD"), From: os.Getenv("BROKA_SMTP_FROM")}
		if err = smtp.Validate(); err != nil {
			return err
		}
		mailer = smtp.Send
		worker.Digest = smtp.Digest
	}
	if cmd == "worker" {
		worker.Run(ctx)
		return nil
	}
	if os.Getenv("BROKA_WORKER") != "off" {
		go worker.RunExtensions(ctx)
	}
	bot, _ := strconv.ParseInt(os.Getenv("BROKA_BOT_ID"), 10, 64)
	token := os.Getenv("BROKA_BOT_TOKEN")
	if token != "" && (len(token) < 32 || bot <= 0) {
		return fmt.Errorf("bot needs BROKA_BOT_ID and a token of at least 32 bytes")
	}
	app := forum.App{PushPublic: worker.Push.Public, DB: db, Base: base, BotID: bot, BotToken: token}
	if key := os.Getenv("BROKA_STRIPE_KEY"); key != "" {
		secret := os.Getenv("BROKA_STRIPE_WEBHOOK")
		if len(secret) < 24 || u.Scheme != "https" {
			return fmt.Errorf("Stripe needs HTTPS and a signing secret")
		}
		app.Billing = forum.Billing{Key: key, SigningSecret: secret}
	}
	if key := os.Getenv("BROKA_MFA_KEY"); key != "" {
		app.MFAKey, err = hex.DecodeString(key)
		if err != nil || len(app.MFAKey) != 32 {
			return fmt.Errorf("BROKA_MFA_KEY needs 64 hex characters")
		}
	}
	app.Mailer = mailer
	var handler http.Handler = app.Handler()
	srv := http.Server{Addr: env("LISTEN", ":3000"), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 75 * time.Second, IdleTimeout: 60 * time.Second, Handler: handler}
	return socket.Serve(ctx, &srv)
}
