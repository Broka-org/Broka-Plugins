package bridge

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5"
)

type PushConfig struct{ Public, Private, Contact string }

func ValidDevice(endpoint, public, auth string) bool {
	u, e := url.Parse(endpoint)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Path == "" || u.Fragment != "" || len(endpoint) > 2048 {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "fcm.googleapis.com", "updates.push.services.mozilla.com", "web.push.apple.com":
	default:
		if !strings.HasSuffix(host, ".notify.windows.com") && !strings.HasSuffix(host, ".push.apple.com") {
			return false
		}
	}
	pub, e := base64.RawURLEncoding.DecodeString(public)
	if e != nil || len(pub) != 65 || pub[0] != 4 {
		return false
	}
	if _, e = ecdh.P256().NewPublicKey(pub); e != nil {
		return false
	}
	key, e := base64.RawURLEncoding.DecodeString(auth)
	return e == nil && len(key) == 16
}
func (w *Worker) pushLoop(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for range 16 {
				ok, e := w.pushOne(ctx)
				if e != nil {
					slog.Error("push delivery failed")
					break
				}
				if !ok {
					break
				}
			}
		}
	}
}
func (w *Worker) pushOne(ctx context.Context) (bool, error) {
	var id, device int64
	var attempts int
	var allowed bool
	var sub webpush.Subscription
	err := w.db.QueryRow(ctx, `WITH job AS (
 UPDATE push_queue SET attempts=attempts+1,due=now()+interval '1 minute' WHERE id=(
 SELECT id FROM push_queue WHERE due<=now() AND (SELECT 'push'=ANY(extensions) FROM config) ORDER BY due FOR UPDATE SKIP LOCKED LIMIT 1) RETURNING *)
 SELECT j.id,j.device,j.attempts,d.endpoint,d.p256dh,d.auth,
 s.expires>now() AND NOT u.banned AND (j.tid IS NULL OR EXISTS(SELECT FROM topics t WHERE t.id=j.tid AND NOT t.hidden AND t.cid IN(
 SELECT cid FROM category_scope(u.id,CASE WHEN u.role IN ('mod','admin') THEN 2 ELSE 1 END))))
 FROM job j JOIN devices d ON d.id=j.device JOIN sessions s ON s.id=d.sid JOIN users u ON u.id=s.uid`).Scan(&id, &device, &attempts, &sub.Endpoint, &sub.Keys.P256dh, &sub.Keys.Auth, &allowed)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if allowed && ValidDevice(sub.Endpoint, sub.Keys.P256dh, sub.Keys.Auth) {
		res, e := webpush.SendNotificationWithContext(ctx, []byte(`{"kind":"notification"}`), &sub, &webpush.Options{HTTPClient: w.client, VAPIDPublicKey: w.Push.Public, VAPIDPrivateKey: w.Push.Private, Subscriber: w.Push.Contact, TTL: 300, Topic: "broka-alerts"})
		status := 0
		if res != nil {
			status = res.StatusCode
			res.Body.Close()
		}
		if status == http.StatusGone || status == 404 {
			_, err = w.db.Exec(ctx, "DELETE FROM devices WHERE id=$1", device)
			return true, err
		}
		if (e != nil || status == 429 || status >= 500) && attempts < 4 {
			return true, nil
		}
	}
	_, err = w.db.Exec(ctx, "DELETE FROM push_queue WHERE id=$1 AND attempts=$2", id, attempts)
	return true, err
}
