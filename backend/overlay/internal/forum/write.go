package forum

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"strings"
	"time"
	"unicode/utf8"
)

var decodeSlots = make(chan struct{}, 3)

func upload(r *request) [][]byte {
	if r.MultipartForm == nil {
		return nil
	}
	files := r.MultipartForm.File["picture"]
	if len(files) == 0 {
		return nil
	}
	if len(files) > 4 {
		invalid()
	}
	select {
	case decodeSlots <- struct{}{}:
		defer func() { <-decodeSlots }()
	case <-r.Done():
		fail(503, "بعداً تلاش کنید.", "Server busy.")
	}
	var out [][]byte
	size, raw := 0, int64(0)
	for _, h := range files {
		raw += h.Size
		if raw > 3<<20 {
			invalid()
		}
		b := decodePhoto(h)
		size += len(b)
		if size > 4<<20 {
			invalid()
		}
		out = append(out, b)
	}
	return out
}
func decodePhoto(header *multipart.FileHeader) []byte {
	f, err := header.Open()
	check(err)
	defer f.Close()
	if header.Size > 3<<20 {
		fail(413, "حداکثر حجم تصویر ۳ مگابایت است.", "Maximum image size is 3 MB.")
	}
	cfg, _, e := image.DecodeConfig(f)
	if e != nil || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 8000000 {
		invalid()
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		invalid()
	}
	im, _, e := image.Decode(f)
	if e != nil {
		invalid()
	}
	var out bytes.Buffer
	check(jpeg.Encode(&out, im, &jpeg.Options{Quality: 86}))
	if out.Len() > 4<<20 {
		invalid()
	}
	return out.Bytes()
}
func clean(parts []string, n, max int) []string {
	a := []string{}
	seen := map[string]bool{}
	for _, s := range parts {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		if utf8.RuneCountInString(s) > max || len(a) >= n || strings.ContainsRune(s, 0) {
			invalid()
		}
		a = append(a, s)
		seen[s] = true
	}
	return a
}

type draft struct {
	Category int64    `json:"category"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Tags     []string `json:"tags"`
	Poll     []string `json:"poll"`
	pictures [][]byte
	Kind     string `json:"kind"`
	Prefix   string `json:"prefix"`
	Days     int64  `json:"days"`
}

func create(r *request) {
	r.writable()
	r.limit("topic", 8)
	d := draft{num(r.PostFormValue("category")), r.val("title", 4, 180), r.val("body", 1, 50000), strings.Split(strings.ReplaceAll(r.val("tags", 0, 250), "،", ","), ","), strings.Split(r.val("poll", 0, 1200), "\n"), upload(r), r.val("kind", 0, 16), r.val("prefix", 0, 24), num(r.PostFormValue("days"))}
	var id int64
	r.tx(func() { id = r.publish(0, d) })
	if r.data["Pending"] == true {
		r.redirect("/?queued=1")
		return
	}
	r.redirect(link(id))
}
func reply(r *request) {
	r.writable()
	r.limit("reply", 25)
	id := r.pathID()
	d := draft{Body: r.val("body", 1, 50000), pictures: upload(r)}
	release, e := r.replies.acquire(r.Context, id)
	check(e)
	defer release()
	r.tx(func() { r.publish(id, d) })
	if r.data["Pending"] == true {
		r.redirect("/?queued=1")
		return
	}
	n := r.data["ReplyCount"].(int64)
	r.redirect(fmt.Sprintf("%s?page=%d#last", link(id), 1+n/25))
}
func (r *request) getTopic(id int64) M {
	return r.one(`SELECT t.*,c.archived,c.access FROM topics t JOIN categories c ON c.id=t.cid WHERE`+visible+`AND t.id=$2 FOR UPDATE OF t FOR SHARE OF c`, r.scope, id)
}
func closed(v any) bool { d, ok := v.(time.Time); return ok && d.Before(time.Now()) }
func (r *request) open(t M) {
	if r.kicked(t["id"].(int64)) {
		denied()
	}
	if r.level < 2 && (t["locked"].(bool) || closed(t["closes"]) || !r.openIDs[t["cid"].(int64)]) {
		denied()
	}
}
func (r *request) notify(uid, tid int64, kind string) {
	if uid != r.uid {
		r.exec("INSERT INTO notices(uid,actor,tid,kind) VALUES($1,$2,$3,$4)", uid, r.uid, tid, kind)
	}
}

// publish is shared by the browser and the bot API. Call inside a transaction.
func (r *request) publish(tid int64, d draft) int64 {
	d.Body = strings.TrimSpace(d.Body)
	d.Title = strings.TrimSpace(d.Title)
	if d.Body == "" || utf8.RuneCountInString(d.Body) > 50000 || strings.ContainsRune(d.Body+d.Title, 0) {
		invalid()
	}
	root := tid == 0
	event := "beforeReply"
	if root {
		event = "beforeTopic"
	}
	guard(r.library().Before(event, map[string]string{"title": d.Title, "body": d.Body, "kind": d.Kind}))
	r.filterText(d.Title + " " + d.Prefix + " " + d.Body + " " + strings.Join(d.Tags, " ") + " " + strings.Join(d.Poll, " "))
	pending := r.pending()
	r.data["Pending"] = pending
	public := false
	if root {
		if n := utf8.RuneCountInString(d.Title); n < 4 || n > 180 {
			invalid()
		}
		tags := clean(d.Tags, 6, 36)
		if strings.TrimSpace(strings.Join(d.Poll, "")) != "" {
			r.requirePackage("polls")
		}
		poll := clean(d.Poll, r.library().Rule("polls", "options", 8), r.library().Rule("polls", "length", 120))
		if len(poll) > 0 && !r.library().Policy("polls", "validatePoll", map[string]string{"count": fmt.Sprint(len(poll))}, len(poll) != 1) {
			invalid()
		}
		r.one("SELECT archived,access FROM categories WHERE id=$1 AND id=ANY($2::bigint[]) FOR SHARE", d.Category, r.scope)
		if !r.openIDs[d.Category] {
			denied()
		}
		public = r.public[d.Category]
		if d.Kind == "" {
			d.Kind = "discussion"
		}
		allowed(d.Kind, []string{"discussion", "question", "suggestion", "article"})
		if d.Days < 0 || d.Days > 365 || len([]rune(d.Prefix)) > 24 || strings.ContainsRune(d.Prefix, 0) {
			invalid()
		}
		tid = r.id("INSERT INTO topics(title,uid,cid,tags,poll,kind,prefix,closes,hidden) VALUES($1,$2,$3,$4,$5,$6,$7,now()+nullif($8::int,0)*interval '1 day',$9) RETURNING id", d.Title, r.uid, d.Category, tags, poll, d.Kind, d.Prefix, d.Days, pending)
	} else {
		t := r.getTopic(tid)
		r.open(t)
		public = r.public[t["cid"].(int64)]
		d.Category = t["cid"].(int64)
	}
	var first []byte
	if len(d.pictures) > 0 {
		first = d.pictures[0]
		r.id("SELECT id FROM users WHERE id=$1 FOR UPDATE", r.uid)
		rules := r.rules()
		used := r.id("SELECT upload_used($1)", r.uid)
		for i, pic := range d.pictures {
			if r.MultipartForm == nil || i >= len(r.MultipartForm.File["picture"]) {
				invalid()
			}
			h := r.MultipartForm.File["picture"][i]
			r.checkUpload(h.Filename, max(h.Size, int64(len(pic))), used, rules)
			used += int64(len(pic))
		}
	}
	// Keep the row lock short. Insert, increment and auto-watch in one trip.
	row := r.one(`WITH posted AS (
 INSERT INTO posts(tid,uid,body,root,picture,hidden,pending,created,site_type) VALUES($1,$2,$3,$4,$5,$6,$6,clock_timestamp(),$8) RETURNING id),
 counted AS (
 UPDATE topics SET active=clock_timestamp(),replies=replies+1 WHERE id=$1 AND NOT $4 AND NOT $6 RETURNING replies::bigint),
 watched AS (
 INSERT INTO watches(uid,tid) SELECT id,$1 FROM users WHERE id=$2 AND auto_watch AND NOT $7 ON CONFLICT DO NOTHING)
 SELECT id,coalesce((SELECT replies FROM counted),0::bigint) AS replies FROM posted`, tid, r.uid, d.Body, root, first, pending, r.bot, r.flag("site_type"))
	pid := row["id"].(int64)
	r.data["ReplyCount"] = row["replies"]
	for i := 1; i < len(d.pictures); i++ {
		r.exec("INSERT INTO media(pid,picture) VALUES($1,$2)", pid, d.pictures[i])
	}
	if !pending {
		r.publishNotice(tid, pid, d.Category, r.uid, d.Body, root, public, r.bot)
	}
	return tid
}
func topicAction(r *request) {
	r.require()
	id := r.pathID()
	action := r.PostFormValue("action")
	r.tx(func() {
		t := r.getTopic(id)
		switch action {
		case "bookmark", "watch":
			table := "bookmarks"
			if action == "watch" {
				table = "watches"
			}
			if r.exec("DELETE FROM "+table+" WHERE uid=$1 AND tid=$2", r.uid, id) == 0 {
				r.exec("INSERT INTO "+table+"(uid,tid) VALUES($1,$2)", r.uid, id)
			}
		case "vote":
			r.writable()
			r.open(t)
			v := num(r.PostFormValue("choice"))
			if v == 0 || r.exec(`INSERT INTO votes(tid,uid,choice) SELECT id,$2,$3::int FROM topics WHERE id=$1 AND cardinality(poll)>=$3 ON CONFLICT(tid,uid) DO UPDATE SET choice=excluded.choice`, id, r.uid, v) == 0 {
				invalid()
			}
		case "rename":
			r.writable()
			r.open(t)
			if t["uid"] != r.uid {
				r.staff()
			}
			r.filterText(r.val("title", 4, 180))
			r.exec("UPDATE topics SET title=$2 WHERE id=$1", id, r.val("title", 4, 180))
			r.audit(action, id)
		case "lock", "pin", "hide", "move", "feature":
			r.staff()
			switch action {
			case "feature":
				r.exec("UPDATE topics SET featured=NOT featured WHERE id=$1", id)
			case "lock":
				r.exec("UPDATE topics SET locked=NOT locked WHERE id=$1", id)
			case "pin":
				r.exec("UPDATE topics SET pinned=NOT pinned WHERE id=$1", id)
			case "hide":
				r.exec("UPDATE topics SET hidden=true WHERE id=$1", id)
			case "move":
				if r.exec("UPDATE topics SET cid=$2 WHERE id=$1 AND EXISTS(SELECT FROM categories WHERE id=$2)", id, num(r.PostFormValue("category"))) == 0 {
					invalid()
				}
			}
			r.audit(action, id)
		default:
			invalid()
		}
	})
	if action == "hide" {
		r.redirect("/")
		return
	}
	r.back()
}
func postAction(r *request) {
	r.require()
	pid := r.pathID()
	act := r.PostFormValue("action")
	if r.PostFormValue("reaction") != "" {
		act = "react"
	}
	r.tx(func() {
		tid := r.id("SELECT tid FROM posts WHERE id=$1", pid)
		t := r.getTopic(tid)
		p := r.one("SELECT * FROM posts WHERE id=$1 AND NOT hidden FOR UPDATE", pid)
		uid := p["uid"].(int64)
		if act != "report" {
			r.writable()
		}
		switch act {
		case "rate":
			r.rate(t, p)
		case "react":
			r.requirePackage("reactions")
			if uid == r.uid {
				denied()
			}
			reaction := r.val("reaction", 1, 30)
			if reaction != "like" && len(r.rows("SELECT code FROM reactions WHERE code=$1 AND enabled", reaction)) == 0 {
				invalid()
			}
			if r.exec("DELETE FROM likes WHERE pid=$1 AND uid=$2 AND reaction=$3", pid, r.uid, reaction) == 0 {
				r.exec("INSERT INTO likes(pid,uid,reaction) VALUES($1,$2,$3) ON CONFLICT(pid,uid) DO UPDATE SET reaction=excluded.reaction", pid, r.uid, reaction)
				r.notify(uid, tid, "like")
			}
		case "like":
			if uid == r.uid {
				denied()
			}
			if r.exec("DELETE FROM likes WHERE pid=$1 AND uid=$2", pid, r.uid) == 0 {
				r.exec("INSERT INTO likes(pid,uid) VALUES($1,$2)", pid, r.uid)
				r.notify(uid, tid, "like")
			}
		case "solve":
			r.open(t)
			if p["root"].(bool) {
				invalid()
			}
			if t["uid"] != r.uid {
				r.staff()
			}
			if t["answer"] == pid {
				r.exec("UPDATE topics SET answer=NULL WHERE id=$1", tid)
			} else {
				r.exec("UPDATE topics SET answer=$2 WHERE id=$1", tid, pid)
				r.notify(uid, tid, "solution")
			}
		case "report":
			r.exec("INSERT INTO reports(uid,pid,reason) VALUES($1,$2,$3)", r.uid, pid, r.val("reason", 3, 500))
		case "edit":
			r.open(t)
			if uid != r.uid {
				r.staff()
			}
			r.filterText(r.val("body", 1, 50000))
			r.exec("INSERT INTO revisions(uid,pid,body) VALUES($1,$2,$3)", r.uid, pid, p["body"])
			r.exec("UPDATE posts SET body=$2,edited=now() WHERE id=$1", pid, r.val("body", 1, 50000))
			r.audit("edit-post", pid)
		case "hide":
			r.staff()
			if p["root"].(bool) {
				invalid()
			}
			r.exec("UPDATE posts SET hidden=true WHERE id=$1", pid)
			r.exec("UPDATE topics SET replies=replies-1,answer=nullif(answer,$2) WHERE id=$1", tid, pid)
			r.audit("hide-post", pid)
		default:
			invalid()
		}
	})
	r.back()
}
