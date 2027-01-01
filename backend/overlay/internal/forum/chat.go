package forum

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"
)

func chat(r *request) {
	r.require()
	if r.data["Config"].(M)["chat_enabled"] != true {
		missing()
	}
	if r.Method == "POST" {
		chatWrite(r)
		return
	}
	id := num(r.URL.Query().Get("room"))
	rooms := r.rows("SELECT * FROM channels WHERE NOT archived AND (cid IS NULL OR cid=ANY($1::bigint[])) ORDER BY id", r.scope)
	r.data["Channels"] = rooms
	if id == 0 && len(rooms) > 0 {
		id = rooms[0]["id"].(int64)
	}
	if id > 0 {
		var ch M
		for _, row := range rooms {
			if row["id"] == id {
				ch = row
			}
		}
		if ch == nil {
			missing()
		}
		if r.URL.Query().Has("events") {
			watchChat(r, id, ch["version"].(int64))
			return
		}
		r.data["Channel"] = ch
		r.data["Joined"] = r.id("SELECT count(*) FROM messenger_members WHERE channel=$1 AND uid=$2", id, r.uid) > 0
		r.data["CanChat"] = r.level == 2 || (!ch["locked"].(bool) && (ch["cid"] == nil || r.openIDs[ch["cid"].(int64)]) && r.data["Config"].(M)["readonly"] == false)
		before := num(r.URL.Query().Get("before"))
		if before == 0 {
			before = 1 << 62
		} else {
			r.data["History"] = true
		}
		const visibleLines = ` FROM chat_lines m JOIN users u ON u.id=m.uid WHERE m.channel=$1 AND NOT m.removed AND NOT blocked_pair($2,m.uid)`
		lines := r.rows(`SELECT m.id,m.uid,wire_stamp('chat_lines',m.id,$2) AS wire,m.body,m.sealed,m.posted,u.avatar,u.name,'chat:'||m.channel||':'||coalesce(m.reply,0) AS scope,
   (SELECT json_build_object('wire',wire_stamp('chat_lines',parent.id,$2),'body',parent.body,'sealed',parent.sealed,'uid',parent.uid::text,'scope','chat:'||parent.channel||':'||coalesce(parent.reply,0)) FROM chat_lines parent WHERE parent.id=m.reply AND parent.channel=m.channel AND NOT parent.removed AND NOT blocked_pair($2,parent.uid)) AS excerpt`+visibleLines+" AND m.id<$3 ORDER BY m.id DESC LIMIT 61", id, r.uid, before)
		if len(lines) > 60 {
			r.data["Older"] = lines[59]["id"]
			lines = lines[:60]
		}
		for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
			lines[i], lines[j] = lines[j], lines[i]
		}
		r.data["Lines"] = lines
		if ch["pin"] != nil {
			r.data["Pinned"] = r.rows("SELECT m.body,m.sealed,wire_stamp('chat_lines',m.id,$2) AS wire,m.uid,'chat:'||m.channel||':'||coalesce(m.reply,0) AS scope,u.name"+visibleLines+" AND m.id=$3", id, r.uid, ch["pin"])
		}
		if r.URL.Query().Has("partial") {
			r.data["UID"] = r.uid
			r.data["CSRF"] = r.csrf
			r.data["Staff"] = r.level == 2
			var buf bytes.Buffer
			check(r.tpl.ExecuteTemplate(&buf, "transcript", r.data))
			r.w.Header().Set("Content-Type", "text/html; charset=utf-8")
			buf.WriteTo(r.w)
			return
		}
	}
	r.render("chat", r.tr("چت‌روم", "Live chat"))
}
func chatWrite(r *request) {
	r.writable()
	r.limit("chat", r.library().Rule("messenger", "messages", 40))
	id := num(r.PostFormValue("room"))
	r.tx(func() {
		ch := r.one("SELECT * FROM channels WHERE id=$1 AND NOT archived AND (cid IS NULL OR cid=ANY($2::bigint[])) FOR UPDATE", id, r.scope)
		switch r.PostFormValue("action") {
		case "send":
			if r.level < 2 && (ch["locked"] == true || (ch["cid"] != nil && !r.openIDs[ch["cid"].(int64)])) {
				denied()
			}
			if r.level < 2 && ch["slow"].(int32) > 0 && r.id("SELECT count(*) FROM chat_lines WHERE channel=$1 AND uid=$2 AND posted>clock_timestamp()-$3::int*interval '1 second'", id, r.uid, ch["slow"]) > 0 {
				fail(429, "زمان انتظار اتاق هنوز تمام نشده است.", "Please wait before sending again.")
			}
			msg := r.sealed("chat", id, 1500)
			reply := num(r.PostFormValue("reply"))
			if reply != 0 {
				r.id("SELECT id FROM chat_lines WHERE channel=$1 AND id=$2 AND NOT removed AND NOT blocked_pair(uid,$3)", id, reply, r.uid)
			}
			r.exec("INSERT INTO chat_lines(channel,uid,body,reply,sealed) VALUES($1,$2,$3,nullif($4::bigint,0),true)", id, r.uid, msg, reply)
		case "pin", "remove":
			line := num(r.PostFormValue("line"))
			who := r.id("SELECT uid FROM chat_lines WHERE channel=$1 AND id=$2 AND NOT removed", id, line)
			if r.PostFormValue("action") == "pin" {
				r.staff()
				r.exec("UPDATE channels SET pin=CASE WHEN pin=$2 THEN NULL ELSE $2 END WHERE id=$1", id, line)
			} else {
				if who != r.uid {
					r.staff()
				}
				r.exec("UPDATE chat_lines SET removed=true WHERE id=$1", line)
				r.exec("UPDATE channels SET pin=NULL WHERE id=$1 AND pin=$2", id, line)
			}
			r.audit("chat-"+r.PostFormValue("action"), line)
		default:
			invalid()
		}
		r.exec("UPDATE channels SET version=version+1 WHERE id=$1", id)
	})
	if r.Header.Get("X-Broka-Chat") == "1" {
		r.w.WriteHeader(204)
		return
	}
	r.redirect(fmt.Sprintf("/chat?room=%d#end", id))
}

// Events carry no text. Every transcript fetch checks session and current access.
// Short streams release their slot and reconnect through the standard middleware.
func watchChat(r *request, id, version int64) {
	f, ok := r.w.(http.Flusher)
	if !ok {
		invalid()
	}
	r.w.Header().Set("Content-Type", "text/event-stream")
	r.w.Header().Set("X-Accel-Buffering", "no")
	fmt.Fprintf(r.w, "retry: 1200\ndata: %d\n\n", version)
	f.Flush()
	sub := &subscription{id, digest(r.cookie("session")), make(chan int64, 1)}
	defer r.subscribe(sub)()
	stop := time.NewTimer(10 * time.Second)
	defer stop.Stop()
	for {
		select {
		case <-r.Done():
			return
		case <-stop.C:
			return
		case v := <-sub.notify:
			if v < 0 {
				fmt.Fprint(r.w, "event: closed\ndata: 0\n\n")
				f.Flush()
				return
			}
			if v != version {
				if _, err := fmt.Fprintf(r.w, "data: %d\n\n", v); err != nil {
					return
				}
				f.Flush()
				version = v
			}
		}
	}
}

// One bounded batch for all active rooms per instance per tick. The stream
// never reserves a connection between checks. Each row is session-specific.
type subscription struct {
	room   int64
	token  []byte
	notify chan int64
}
type chatHub struct {
	sync.Mutex
	clients map[*subscription]struct{}
}

func (a *App) subscribe(s *subscription) func() {
	h := &a.chatHub
	h.Lock()
	if h.clients == nil {
		h.clients = make(map[*subscription]struct{})
		go a.pollChat()
	}
	h.clients[s] = struct{}{}
	h.Unlock()
	return func() { h.Lock(); delete(h.clients, s); h.Unlock() }
}
func (a *App) pollChat() {
	h := &a.chatHub
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for range tick.C {
		h.Lock()
		if len(h.clients) == 0 {
			h.clients = nil
			h.Unlock()
			return
		}
		subs := make([]*subscription, 0, len(h.clients))
		for s := range h.clients {
			subs = append(subs, s)
		}
		h.Unlock()
		a.dispatchChat(subs)
	}
}

func (a *App) dispatchChat(subs []*subscription) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ids, tokens := make([]int64, len(subs)), make([][]byte, len(subs))
	versions := make([]int64, len(subs))
	for i, s := range subs {
		ids[i], tokens[i], versions[i] = s.room, s.token, -1
	}
	rows, err := a.DB.Query(ctx, `SELECT w.n,c.version
 FROM unnest($1::bigint[],$2::bytea[]) WITH ORDINALITY AS w(room,token,n)
 JOIN channels c ON c.id=w.room JOIN config cfg ON cfg.chat_enabled
 JOIN sessions s ON s.token=w.token JOIN users u ON u.id=s.uid
 WHERE NOT c.archived AND NOT u.banned AND s.sso_from IS NULL AND s.expires>now() AND EXISTS(SELECT FROM addons WHERE id='messenger' AND NOT disabled)
 AND (c.cid IS NULL OR c.cid IN (SELECT cid FROM category_scope(u.id,CASE WHEN u.role IN ('admin','mod') THEN 2 ELSE 1 END)))`, ids, tokens)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var n, v int64
		if rows.Scan(&n, &v) != nil {
			return
		}
		versions[n-1] = v
	}
	if rows.Err() != nil {
		return
	}
	for i, s := range subs {
		select {
		case s.notify <- versions[i]:
		default:
		}
	}
}
