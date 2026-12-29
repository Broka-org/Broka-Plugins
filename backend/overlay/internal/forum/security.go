package forum

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"fmt"
	"html/template"
	"image/png"
	"time"

	"github.com/pquerna/otp/totp"
)

func (r *request) event(id int64, kind string) {
	r.exec("INSERT INTO security_events(uid,kind,agent) VALUES($1,$2,$3)", id, kind, clip(r.UserAgent(), 160))
}
func (r *request) proof() {
	r.require()

	p := r.one("SELECT pass FROM users WHERE id=$1 AND NOT banned FOR UPDATE", r.uid)
	hash, _ := p["pass"].(string)
	if !verify(r.PostFormValue("password"), hash) {
		denied()
	}
}
func (r *request) box() cipher.AEAD {
	if len(r.MFAKey) != 32 {
		fail(503, "کلید ورود دومرحله‌ای روی سرور تنظیم نشده است.", "MFA key unavailable.")
	}
	b, e := aes.NewCipher(r.MFAKey)
	check(e)
	a, e := cipher.NewGCMWithRandomNonce(b)
	check(e)
	return a
}
func (r *request) openSeed(id int64, raw []byte) string {
	data, e := r.box().Open(nil, nil, raw, []byte(fmt.Sprint(id)))
	check(e)
	return string(data)
}
func matchingStep(secret, code string, now time.Time, last int64) int64 {
	for _, offset := range []int64{0, -1, 1} {
		step := now.Unix()/30 + offset
		if step <= last {
			continue
		}
		expected, err := totp.GenerateCode(secret, time.Unix(step*30, 0))
		if err == nil && equal(expected, code) {
			return step
		}
	}
	return -1
}
func (r *request) verifyFactor(id int64, setup bool) {
	f := r.rows("SELECT * FROM factors WHERE uid=$1 AND (enabled OR issued>now()-interval '10 minutes') FOR UPDATE", id)
	if len(f) == 0 || f[0]["enabled"] == setup {
		denied()
	}
	code := r.val("code", 6, 80)
	if !setup && len(code) > 6 && r.exec("DELETE FROM recovery_codes WHERE uid=$1 AND token=$2", id, digest(code)) == 1 {
		r.event(id, "backup-code")
		return
	}
	step := matchingStep(r.openSeed(id, f[0]["secret"].([]byte)), code, time.Now(), f[0]["last_step"].(int64))
	if step < 0 {
		fail(401, "کد معتبر نیست یا قبلاً مصرف شده است.", "Invalid or previously used code.")
	}
	r.exec("UPDATE factors SET enabled=true,last_step=$2 WHERE uid=$1", id, step)
}
func (r *request) beginLogin(id int64) string {
	if !r.one("SELECT EXISTS(SELECT FROM factors WHERE uid=$1 AND enabled) AS yes", id)["yes"].(bool) {
		return r.session(id)
	}
	token := random()
	r.exec("INSERT INTO challenges(token,uid,expires) VALUES($1,$2,now()+interval '5 minutes')", digest(token), id)
	r.set("challenge", token, 300)
	return ""
}
func challenge(r *request) {
	token := digest(r.cookie("challenge"))
	if r.Method == "GET" {
		r.data["NextURL"] = local(r.URL.Query().Get("next"))
		r.render("challenge", r.tr("ورود دومرحله‌ای", "Two-step verification"))
		return
	}
	r.limit("challenge", 7)
	// Never hold a DB connection or an account lock during a peer request.
	pending := r.one(`SELECT c.uid,c.sso_from::text AS sso_from,c.sso_grant AS authorized,
        u.role,u.verified,u.sso_reverse,u.sso_grant,u.sso_sub,u.sso_peer
        FROM challenges c JOIN users u ON u.id=c.uid WHERE c.token=$1 AND c.expires>now() AND NOT u.banned`, token)
	uid := pending["uid"].(int64)
	r.throttle("challenge:"+fmt.Sprint(uid), 12)
	if pending["sso_from"] != nil && (pending["authorized"] != pending["sso_grant"] || !r.federation().Validate(r.Context, r.data["Config"].(M), pending, "")) {
		denied()
	}
	var tok string
	r.tx(func() {
		r.id("SELECT id FROM users WHERE id=$1 AND NOT banned FOR UPDATE", uid)
		record := r.one("DELETE FROM challenges WHERE token=$1 AND uid=$2 AND expires>now() RETURNING sso_from::text AS source,sso_grant", token, uid)
		if record["source"] != pending["sso_from"] || record["sso_grant"] != pending["authorized"] {
			denied()
		}
		if record["source"] != nil {
			if r.id(`SELECT count(*) FROM users u CROSS JOIN config c WHERE u.id=$1 AND u.role='member'
             AND c.sso_enabled AND c.sso_reverse AND c.sso_peer=$2 AND u.sso_reverse AND u.sso_peer=$2
             AND u.sso_grant=$3 AND (NOT c.sso_verified OR u.verified)`, uid, r.BlogURL, record["sso_grant"]) != 1 {
				denied()
			}
		}
		r.verifyFactor(uid, false)
		tok = r.session(uid)
		if record["source"] != nil {
			r.markSSO(tok, record["source"].(string))
		}
	})
	r.set("challenge", "", -1)
	r.welcome(tok)
}
func securityPage(r *request) {
	r.require()
	d := r.data
	d["Sessions"] = r.rows("SELECT id,started,agent,token=$2 AS current FROM sessions WHERE uid=$1 AND expires>now() ORDER BY started DESC", r.uid, digest(r.cookie("session")))
	d["SecurityLog"] = r.rows("SELECT kind,at,agent FROM security_events WHERE uid=$1 ORDER BY id DESC LIMIT 15", r.uid)
	d["Security"] = r.one(`SELECT verified,EXISTS(SELECT FROM factors WHERE uid=$1 AND enabled) AS mfa,
 EXISTS(SELECT FROM identities WHERE uid=$1) AS connected,(SELECT count(*) FROM recovery_codes WHERE uid=$1) AS remaining FROM users WHERE id=$1`, r.uid)
	d["PushKey"] = r.PushPublic
	if r.has("push") && r.PushPublic != "" {
		d["PushEnabled"] = r.one("SELECT EXISTS(SELECT FROM devices d JOIN sessions s ON s.id=d.sid WHERE s.token=$1) AS active", digest(r.cookie("session")))["active"]
	}
	d["KeyReady"] = len(r.MFAKey) == 32
	d["Warnings"] = r.rows("SELECT reason,points,at FROM warnings WHERE uid=$1 ORDER BY id DESC LIMIT 20", r.uid)
	d["Sent"] = r.URL.Query().Has("sent")
	r.render("security", r.tr("امنیت و دستگاه‌ها", "Security and devices"))
}
func securityAction(r *request) {
	r.require()
	r.limit("confirm", 6)
	act := r.val("action", 1, 32)
	switch act {
	case "revoke":
		r.exec("DELETE FROM sessions WHERE uid=$1 AND id=$2 AND token<>$3", r.uid, num(r.PostFormValue("id")), digest(r.cookie("session")))
		r.event(r.uid, "revoke")
		r.redirect("/security")
		return
	case "verify-email":
		if r.Mailer == nil {
			denied()
		}
		r.limit("verification", 2)
		tok := random()
		s := r.rows(`INSERT INTO email_checks(uid,token,expires) VALUES($1,$2,now()+interval '30 minutes') ON CONFLICT(uid) DO UPDATE SET token=excluded.token,expires=excluded.expires WHERE email_checks.expires<now()+interval '29 minutes' RETURNING (SELECT email FROM users WHERE id=$1) AS email`, r.uid, digest(tok))
		if len(s) > 0 {
			ctx, cancel := context.WithTimeout(r.Context, 8*time.Second)
			defer cancel()
			if err := r.Mailer(ctx, s[0]["email"].(string), r.Base+"/verify#"+tok); err != nil {
				fail(503, "ارسال ایمیل ناموفق بود.", "Email delivery failed.")
			}
		}
		r.redirect("/security?sent=1")
		return
	}
	r.tx(func() {
		if act != "enable" {
			r.proof()
		} else {
			r.id("SELECT id FROM users WHERE id=$1 FOR UPDATE", r.uid)
		}
		switch act {
		case "enroll":
			k, err := totp.Generate(totp.GenerateOpts{Issuer: "Broka", AccountName: fmt.Sprint(r.data["Me"].(M)["name"]) + "-" + fmt.Sprint(r.uid)})
			check(err)
			ct := r.box().Seal(nil, nil, []byte(k.Secret()), []byte(fmt.Sprint(r.uid)))
			if r.exec("INSERT INTO factors(uid,secret) VALUES($1,$2) ON CONFLICT(uid) DO UPDATE SET secret=excluded.secret,issued=now() WHERE NOT factors.enabled", r.uid, ct) == 0 {
				denied()
			}
			im, err := k.Image(230, 230)
			check(err)
			var b bytes.Buffer
			check(png.Encode(&b, im))
			r.data["QR"] = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes()))
			r.data["Seed"] = k.Secret()
		case "enable":
			r.verifyFactor(r.uid, true)
			codes := []string{}
			for i := 0; i < 8; i++ {
				code := random()[:18]
				r.exec("INSERT INTO recovery_codes VALUES($1,$2)", r.uid, digest(code))
				codes = append(codes, code)
			}
			r.data["Codes"] = codes
		case "disable":
			r.verifyFactor(r.uid, false)
			r.exec("DELETE FROM recovery_codes WHERE uid=$1", r.uid)
			r.exec("DELETE FROM factors WHERE uid=$1", r.uid)
		case "unlink":
			r.exec("DELETE FROM identities WHERE uid=$1", r.uid)
		default:
			invalid()
		}
		if act != "enroll" {
			r.exec("DELETE FROM sessions WHERE uid=$1 AND token<>$2", r.uid, digest(r.cookie("session")))
			r.exec("DELETE FROM challenges WHERE uid=$1", r.uid)
		}
		r.event(r.uid, act)
	})
	if act == "enroll" || act == "enable" {
		securityPage(r)
	} else {
		r.redirect("/security")
	}
}
func verifyEmail(r *request) {
	r.require()
	if r.Method == "GET" {
		r.render("verify", r.tr("تأیید ایمیل", "Confirm email"))
		return
	}
	r.tx(func() {
		if r.exec("DELETE FROM email_checks WHERE uid=$1 AND token=$2 AND expires>now()", r.uid, digest(r.val("token", 43, 43))) != 1 {
			invalid()
		}
		r.exec("UPDATE users SET verified=true WHERE id=$1", r.uid)
		r.event(r.uid, "verified")
	})
	r.redirect("/security")
}
