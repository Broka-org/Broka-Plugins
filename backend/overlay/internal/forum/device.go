package forum

import "broka/internal/bridge"

func device(r *request) {
	r.limit("device", r.library().Rule("push", "devices", 10))
	r.require()
	if r.PushPublic == "" {
		missing()
	}
	sid := r.id("SELECT id FROM sessions WHERE token=$1 AND uid=$2 AND expires>now()", digest(r.cookie("session")), r.uid)
	if r.PostFormValue("action") == "remove" {
		r.exec("DELETE FROM devices WHERE sid=$1", sid)
	} else {
		endpoint, pub, auth := r.val("endpoint", 1, 2048), r.val("p256dh", 1, 120), r.val("auth", 1, 36)
		if !bridge.ValidDevice(endpoint, pub, auth) {
			invalid()
		}
		r.exec("INSERT INTO devices(sid,endpoint,p256dh,auth) VALUES($1,$2,$3,$4) ON CONFLICT(sid) DO UPDATE SET endpoint=excluded.endpoint,p256dh=excluded.p256dh,auth=excluded.auth", sid, endpoint, pub, auth)
	}
	writeJSON(r, M{"ok": true})
}
