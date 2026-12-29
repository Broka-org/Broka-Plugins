package forum

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Billing struct {
	Key, SigningSecret string
	client             *http.Client
}

func (b Billing) active() bool { return b.Key != "" && b.SigningSecret != "" }
func upgrades(r *request) {
	r.require()
	r.data["Plans"] = r.rows(r.library().Query("memberships", "offers"), r.uid, r.Billing.active())
	r.data["PaidReturn"] = r.URL.Query().Has("return")
	r.render("upgrades", r.tr("عضویت‌ها", "Memberships"))
}
func checkout(r *request) {
	r.require()
	if !r.Billing.active() {
		missing()
	}
	r.limit("checkout", r.library().Rule("memberships", "checkout", 5))
	id := num(r.PostFormValue("team"))
	plan := r.one("SELECT price,days FROM teams WHERE id=$1 AND price<>'' AND NOT EXISTS(SELECT FROM memberships WHERE team=$1 AND uid=$2 AND expires IS NULL)", id, r.uid)
	ref := random()
	values := url.Values{"mode": {"payment"}, "client_reference_id": {ref}, "line_items[0][price]": {plan["price"].(string)}, "line_items[0][quantity]": {"1"}, "success_url": {r.Base + "/upgrades?return=1"}, "cancel_url": {r.Base + "/upgrades"}}
	q, err := http.NewRequestWithContext(r.Context, http.MethodPost, "https://api.stripe.com/v1/checkout/sessions", strings.NewReader(values.Encode()))
	check(err)
	q.Header.Set("Authorization", "Bearer "+r.Billing.Key)
	q.Header.Set("Idempotency-Key", ref)
	q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c := r.Billing.client
	if c == nil {
		c = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, err := c.Do(q)
	if err != nil {
		fail(502, "سرویس پرداخت پاسخ نداد.", "Payment provider unavailable.")
	}
	defer res.Body.Close()
	var order struct{ ID, URL string }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&order) != nil || order.ID == "" || !strings.HasPrefix(order.URL, "https://checkout.stripe.com/") {
		fail(502, "ایجاد سفارش انجام نشد.", "Checkout was not created.")
	}
	r.exec("INSERT INTO purchases(ref,uid,team,days,session) VALUES($1,$2,$3,$4,$5)", ref, r.uid, id, plan["days"], order.ID)
	// The hosted provider displays the configured price and collects payment details.
	r.w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self' https://checkout.stripe.com; frame-ancestors 'none'")
	r.redirect(order.URL)
}
func validStripeSignature(secret, header string, body []byte, now int64) bool {
	var ts string
	var sigs []string
	for _, field := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(field), "=")
		if k == "t" {
			ts = v
		} else if k == "v1" {
			sigs = append(sigs, v)
		}
	}
	t, e := strconv.ParseInt(ts, 10, 64)
	if secret == "" || e != nil || t < now-300 || t > now+300 {
		return false
	}
	m := hmac.New(sha256.New, []byte(secret))
	fmt.Fprint(m, ts+".")
	m.Write(body)
	for _, sig := range sigs {
		b, err := hex.DecodeString(sig)
		if err == nil && hmac.Equal(b, m.Sum(nil)) {
			return true
		}
	}
	return false
}
func (a *App) stripe(w http.ResponseWriter, q *http.Request) {
	if !a.Billing.active() {
		http.NotFound(w, q)
		return
	}
	b, e := io.ReadAll(http.MaxBytesReader(w, q.Body, 1<<20))
	if e != nil || !validStripeSignature(a.Billing.SigningSecret, q.Header.Get("Stripe-Signature"), b, time.Now().Unix()) {
		http.Error(w, "invalid event", 400)
		return
	}
	var event struct {
		Type string
		Data struct {
			Object struct {
				ID, Mode string
				Status   string `json:"payment_status"`
				Ref      string `json:"client_reference_id"`
			}
		}
	}
	if json.Unmarshal(b, &event) != nil {
		http.Error(w, "invalid event", 400)
		return
	}
	o := event.Data.Object
	if (event.Type == "checkout.session.completed" || event.Type == "checkout.session.async_payment_succeeded") && o.Status == "paid" && o.Mode == "payment" {
		// Consume the payment and extend access in one atomic statement. A replay
		// produces no input rows, even with concurrent worker processes.
		_, e = a.DB.Exec(q.Context(), `WITH paid AS (UPDATE purchases SET paid=now() WHERE ref=$1 AND session=$2 AND paid IS NULL RETURNING uid,team,days)
   INSERT INTO memberships(uid,team,expires) SELECT uid,team,now()+days*interval '1 day' FROM paid
   ON CONFLICT(uid,team) DO UPDATE SET expires=CASE WHEN memberships.expires IS NULL THEN NULL ELSE greatest(memberships.expires,now())+(excluded.expires-now()) END`, o.Ref, o.ID)
		if e != nil {
			http.Error(w, "retry", 503)
			return
		}
	}
	w.WriteHeader(204)
}
