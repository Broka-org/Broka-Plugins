package forum

import "fmt"

func messages(r *request) {
	r.require()
	to := num(r.URL.Query().Get("to"))
	if to > 0 {
		r.data["To"] = r.one("SELECT id,name FROM users WHERE id=$1 AND id<>$2 AND NOT banned AND listed AND NOT blocked_pair(id,$2)", to, r.uid)
	}
	r.data["Items"] = r.messagePage(r.rows(`SELECT m.*,wire_stamp('mail',m.id,$1) AS wire,'dm:'||least(m.sender,m.recipient)||':'||greatest(m.sender,m.recipient) AS scope,u.name,u.avatar,u.id AS other FROM mail m JOIN users u ON u.id=CASE WHEN sender=$1 THEN recipient ELSE sender END WHERE (sender=$1 OR recipient=$1) AND ($2::bigint=0 OR u.id=$2) AND NOT blocked_pair(m.sender,m.recipient) AND m.id<$3 ORDER BY m.id DESC LIMIT 51`, r.uid, to, r.messageCursor()))
	r.render("messages", r.tr("پیام‌های خصوصی", "Private messages"))
}
func sendMail(r *request) {
	r.writable()
	r.limit("mail", 10)
	to := num(r.PostFormValue("to"))
	if to == r.uid {
		invalid()
	}
	r.tx(func() {
		// Serialize with relation changes, and hold the recipient's preferences through delivery.
		r.exec("SELECT pg_advisory_xact_lock(hashtextextended('pair:'||least($1::bigint,$2::bigint)::text||':'||greatest($1::bigint,$2::bigint)::text,0))", r.uid, to)
		r.id("SELECT id FROM users WHERE id=$1 FOR SHARE", to)
		body := r.sealed("dm", to, 5000)
		r.exec("INSERT INTO mail(sender,recipient,body,sealed) VALUES($1,$2,$3,true)", r.uid, to, body)
	})
	r.redirect(fmt.Sprintf("/messages?to=%d", to))
}

func readMail(r *request) {
	r.require()
	last := num(r.PostFormValue("last"))
	if last <= 0 {
		invalid()
	}
	r.exec("UPDATE mail SET unread=false WHERE recipient=$1 AND id<=$2 AND ($3::bigint=0 OR sender=$3) AND unread AND NOT blocked_pair(sender,$1)", r.uid, last, num(r.PostFormValue("to")))
	r.back()
}

func roomList(r *request) {
	r.require()
	r.data["Rooms"] = r.rows("SELECT r.*,p.starred FROM rooms r JOIN participants p ON p.room=r.id WHERE p.uid=$1 ORDER BY p.starred DESC,r.updated DESC LIMIT 100", r.uid)
	if id := num(r.URL.Query().Get("id")); id > 0 {
		r.data["Room"] = r.one("SELECT r.*,r.seal_id::text AS seal,p.starred FROM rooms r JOIN participants p ON p.room=r.id WHERE p.uid=$1 AND r.id=$2", r.uid, id)
		r.data["People"] = r.rows("SELECT u.name,u.id FROM participants p JOIN users u ON u.id=p.uid WHERE room=$1 ORDER BY p.joined", id)
		r.data["Chat"] = r.messagePage(r.rows("SELECT rp.id,rp.uid,wire_stamp('room_posts',rp.id,$2) AS wire,rp.sealed,rp.body,rp.at,u.name,u.avatar,'group:'||rm.seal_id::text AS scope FROM room_posts rp JOIN users u ON u.id=rp.uid JOIN rooms rm ON rm.id=rp.room JOIN participants p ON p.room=rp.room AND p.uid=$2 WHERE rp.room=$1 AND NOT blocked_pair(rp.uid,$2) AND rp.id>p.first_sealed AND rp.id<$3 ORDER BY rp.id DESC LIMIT 51", id, r.uid, r.messageCursor()))
	}
	r.render("rooms", r.tr("مکالمه‌های گروهی", "Group conversations"))
}
func rooms(r *request) {
	r.writable()
	r.limit("rooms", 20)
	id := num(r.PostFormValue("room"))
	act := r.val("action", 1, 20)
	r.tx(func() {
		if act == "create" {
			if !roomToken.MatchString(r.PostFormValue("seal")) {
				invalid()
			}
			id = r.id("INSERT INTO rooms(subject,owner,seal_id) VALUES($1,$2,$3::uuid) RETURNING id", r.val("subject", 2, 120), r.uid, r.PostFormValue("seal"))
			r.exec("INSERT INTO participants(room,uid) VALUES($1,$2)", id, r.uid)
		}
		room := r.one("SELECT r.owner FROM rooms r JOIN participants p ON p.room=r.id WHERE p.uid=$1 AND r.id=$2 FOR UPDATE OF r", r.uid, id)
		switch act {
		case "create", "invite":
			if room["owner"] != r.uid {
				denied()
			}
			if r.id("SELECT count(*) FROM participants WHERE room=$1", id) >= 30 {
				invalid()
			}
			if r.exec(`INSERT INTO participants(room,uid,first_sealed) SELECT $1,u.id,(SELECT coalesce(max(id),0) FROM room_posts WHERE room=$1) FROM users u JOIN messenger_keys k ON k.uid=u.id WHERE lower(name)=lower($2) AND u.id<>$3 AND NOT banned AND listed AND allow_dm AND allow_invite AND pass IS NOT NULL AND (NOT contacts_only OR EXISTS(SELECT FROM relations WHERE uid=u.id AND other=$3 AND kind='follow')) AND NOT EXISTS(SELECT FROM relations WHERE ((uid=u.id AND other=$3) OR (uid=$3 AND other=u.id)) AND kind IN ('block','ignore')) ON CONFLICT DO NOTHING`, id, r.val("name", 2, 40), r.uid) != 1 {
				invalid()
			}
			if act == "invite" {
				return
			}
			fallthrough
		case "send":
			body := r.sealed("group", id, 5000)
			r.exec("INSERT INTO room_posts(room,uid,body,sealed) VALUES($1,$2,$3,true)", id, r.uid, body)
			r.exec("UPDATE rooms SET updated=now() WHERE id=$1", id)
		case "star":
			r.exec("UPDATE participants SET starred=NOT starred WHERE uid=$1 AND room=$2", r.uid, id)
		case "leave":
			r.exec("DELETE FROM participants WHERE uid=$1 AND room=$2", r.uid, id)
			if room["owner"] == r.uid {
				r.exec("UPDATE rooms SET owner=coalesce((SELECT uid FROM participants WHERE room=$1 ORDER BY joined LIMIT 1),owner) WHERE id=$1", id)
			}
			id = 0
		default:
			invalid()
		}
	})
	r.redirect(fmt.Sprintf("/rooms?id=%d", id))
}
