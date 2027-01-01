package forum

import (
	"broka/internal/sealed"
	"fmt"
	"regexp"
	"strconv"
)

func conversationKeys(r *request) {
	r.require()
	r.w.Header().Set("Cache-Control", "private, no-store")
	if r.Method == "POST" {
		r.writable()
		r.limit("messenger-key", 6)
		v := sealed.Vault{Public: sealed.Public{Box: r.PostFormValue("box"), Sign: r.PostFormValue("sign")}, Salt: r.PostFormValue("salt"), IV: r.PostFormValue("iv"), Vault: r.PostFormValue("vault")}
		if !v.Valid() {
			invalid()
		}
		if r.exec("INSERT INTO messenger_keys(uid,box,signing,salt,iv,vault) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING", r.uid, v.Box, v.Sign, v.Salt, v.IV, v.Vault) != 1 {
			fail(409, "کلید قبلاً ثبت شده است.", "A key is already registered.")
		}
	}
	out := M{"uid": strconv.FormatInt(r.uid, 10)}
	if rows := r.rows("SELECT box,signing AS sign,salt,iv,vault,coalesce(vault_uid,uid)::text AS vault_uid FROM messenger_keys WHERE uid=$1", r.uid); len(rows) > 0 {
		out["bundle"] = rows[0]
	}
	writeJSON(r, out)
}

func dmScope(one, two int64) string { return fmt.Sprintf("dm:%d:%d", min(one, two), max(one, two)) }

var roomToken = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$")

// The exact recipient set is recomputed under the room lock at delivery.
// Clients must reseal after a membership change. No unencrypted fallback exists.
func (r *request) recipients(kind string, id int64) (string, map[string]sealed.Public) {
	r.require()
	var rows []M
	var scope string
	const cols = "SELECT u.id::text AS uid,k.box,k.signing FROM users u LEFT JOIN messenger_keys k ON k.uid=u.id "
	switch kind {
	case "new", "dm":
		if kind == "new" {
			id = r.id("SELECT id FROM users WHERE lower(name)=lower($1) AND listed AND NOT banned", r.val("name", 2, 40))
		}
		if id <= 0 || id == r.uid {
			invalid()
		}
		rows = r.rows(cols+`WHERE u.id=$1 OR (u.id=$2 AND u.allow_dm AND u.pass IS NOT NULL AND NOT u.banned AND u.listed
    AND (NOT u.contacts_only OR EXISTS(SELECT FROM relations WHERE uid=u.id AND other=$1 AND kind='follow')) AND NOT EXISTS(SELECT FROM relations WHERE ((uid=u.id AND other=$1) OR (uid=$1 AND other=u.id)) AND kind IN ('ignore','block')))`, r.uid, id)
		if len(rows) != 2 {
			fail(422, "دریافت پیام فعال نیست.", "Member cannot receive messages.")
		}
		scope = dmScope(r.uid, id)
		if kind == "new" {
			token := r.PostFormValue("seal")
			if !roomToken.MatchString(token) {
				invalid()
			}
			scope = "group:" + token
		}
	case "group":
		room := r.one("SELECT seal_id::text AS seal FROM rooms r JOIN participants p ON p.room=r.id WHERE r.id=$1 AND p.uid=$2", id, r.uid)
		scope = "group:" + room["seal"].(string)
		rows = r.rows(cols+"JOIN participants p ON p.uid=u.id WHERE p.room=$1 AND NOT u.banned AND NOT blocked_pair(u.id,$2)", id, r.uid)
	case "chat":
		if r.data["Config"].(M)["chat_enabled"] != true {
			missing()
		}
		ch := r.one("SELECT cid FROM channels WHERE id=$1 AND NOT archived AND (cid IS NULL OR cid=ANY($2::bigint[]))", id, r.scope)
		scope = fmt.Sprintf("chat:%d:%d", id, num(r.PostFormValue("reply")))
		rows = r.rows(cols+`JOIN messenger_members m ON m.uid=u.id WHERE m.channel=$1 AND NOT u.banned AND NOT blocked_pair(u.id,$3) AND
   ($2::bigint IS NULL OR EXISTS(SELECT FROM category_scope(u.id,CASE WHEN u.role IN('admin','mod') THEN 2 ELSE 1 END) WHERE cid=$2)) LIMIT 257`, id, ch["cid"], r.uid)
	default:
		invalid()
	}
	if len(rows) > sealed.MaxRecipients {
		fail(409, "ظرفیت اتاق تکمیل است.", "Room at capacity.")
	}
	keys := make(map[string]sealed.Public, len(rows))
	for _, m := range rows {
		if m["box"] == nil {
			fail(409, "ابتدا همهٔ گیرندگان باید پیام‌های رمزگذاری‌شده را فعال کنند.", "All recipients must enable encrypted messages first.")
		}
		keys[m["uid"].(string)] = sealed.Public{Box: m["box"].(string), Sign: m["signing"].(string)}
	}
	if _, ok := keys[strconv.FormatInt(r.uid, 10)]; !ok {
		denied()
	}
	return scope, keys
}
func conversationMembers(r *request) {
	r.require()
	r.limit("message-directory", 80)
	id := num(r.PostFormValue("id"))
	kind := r.PostFormValue("kind")
	if kind == "join" || kind == "leave" {
		if r.data["Config"].(M)["chat_enabled"] != true {
			missing()
		}
		r.tx(func() {
			r.id("SELECT id FROM channels WHERE id=$1 AND NOT archived AND (cid IS NULL OR cid=ANY($2::bigint[])) FOR UPDATE", id, r.scope)
			if kind == "leave" {
				r.exec("DELETE FROM messenger_members WHERE channel=$1 AND uid=$2", id, r.uid)
				return
			}
			if r.id("SELECT count(*) FROM messenger_members WHERE channel=$1 AND uid<>$2", id, r.uid) >= sealed.MaxRecipients {
				fail(409, "اتاق پر است.", "Room full.")
			}
			r.id("SELECT uid FROM messenger_keys WHERE uid=$1", r.uid)
			r.exec("INSERT INTO messenger_members(channel,uid) VALUES($1,$2) ON CONFLICT DO NOTHING", id, r.uid)
		})
		r.w.WriteHeader(204)
		return
	}
	scope, keys := r.recipients(kind, id)
	writeJSON(r, M{"scope": scope, "peers": keys})
}
func (r *request) sealed(kind string, id int64, limit int) string {
	scope, keys := r.recipients(kind, id)
	raw := r.PostFormValue("envelope")
	nonce, ok := sealed.Verify(raw, strconv.FormatInt(r.uid, 10), scope, keys, limit)
	if !ok || r.PostForm.Has("body") || r.PostForm.Has("message") {
		fail(422, "فقط پیام رمزگذاری‌شده با کلیدهای فعلی پذیرفته می‌شود.", "A signed encrypted message for current members is required.")
	}
	if r.exec("INSERT INTO messenger_receipts(uid,nonce) VALUES($1,$2) ON CONFLICT DO NOTHING", r.uid, nonce) != 1 {
		fail(409, "پیام تکراری است.", "Message already delivered.")
	}
	return raw
}

// Fetch one extra record to offer cursor navigation without counting a thread.
func (r *request) messageCursor() int64 {
	if before := num(r.URL.Query().Get("before")); before > 0 {
		r.data["Archive"] = true
		return before
	}
	return 1<<63 - 1
}
func (r *request) messagePage(items []M) []M {
	if len(items) > 50 {
		r.data["NextMessage"] = items[49]["id"]
		return items[:50]
	}
	return items
}

func conversationPoll(r *request) {
	r.require()
	r.limit("message-poll", 120)
	var last int64
	if id := num(r.URL.Query().Get("group")); id != 0 {
		last = r.id("SELECT coalesce((SELECT max(id) FROM room_posts WHERE room=p.room AND id>p.first_sealed AND NOT blocked_pair(uid,$2)),0) FROM participants p WHERE p.room=$1 AND p.uid=$2", id, r.uid)
	} else {
		last = r.id("SELECT coalesce(max(id),0) FROM mail WHERE (sender=$1 OR recipient=$1) AND NOT blocked_pair(sender,recipient) AND ($2::bigint=0 OR sender=$2 OR recipient=$2)", r.uid, num(r.URL.Query().Get("to")))
	}
	writeJSON(r, M{"last": fmt.Sprint(last)})
}
