package forum

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var mentionRE = regexp.MustCompile(`@\[([^\]\n]{2,40})\]|@([\pL\pN_]{2,40})`)

func (r *request) filterText(body string) {
	if r.level == 2 {
		return
	}
	s := strings.ToLower(body)
	for _, term := range strings.Split(r.data["Config"].(M)["blocked_words"].(string), "\n") {
		if word := strings.TrimSpace(term); word != "" && strings.Contains(s, strings.ToLower(word)) {
			fail(422, "این نوشته شامل عبارت غیرمجاز است.", "This message contains a blocked phrase.")
		}
	}
}
func (r *request) pending() bool {
	if r.level == 2 {
		return false
	}
	if r.data["Review"] == true {
		return true
	}
	switch r.data["Config"].(M)["review_mode"] {
	case "all":
		return true
	case "first":
		return !r.one("SELECT EXISTS(SELECT FROM posts p JOIN topics t ON t.id=p.tid WHERE p.uid=$1 AND NOT p.hidden AND NOT t.hidden) AS trusted", r.uid)["trusted"].(bool)
	}
	return false
}
func (r *request) publishNotice(tid, pid, cid, author int64, body string, root, public, bot bool) {
	names := []string{}
	for _, m := range mentionRE.FindAllStringSubmatch(body, 12) {
		names = append(names, strings.ToLower(m[1]+m[2]))
	}
	// A watcher mentioned in the same post receives a single, higher-priority alert.
	r.exec(`WITH mentioned AS (
 INSERT INTO notices(uid,actor,tid,kind)
 SELECT id,$2,$1,'mention' FROM users u WHERE lower(name)=ANY($3) AND mention_alerts AND NOT banned AND id<>$2
 AND NOT EXISTS(SELECT FROM relations WHERE uid=u.id AND other=$2 AND kind IN ('ignore','block')) RETURNING uid)
 SELECT notify_page($4,0,statement_timestamp(),ARRAY(SELECT uid FROM mentioned))`, tid, author, names, pid)

}

func (r *request) review(pid int64, accept bool) {
	r.staff()
	p := r.one(`SELECT p.uid,p.tid,p.root,p.body,t.cid,u.role,t.hidden AS topic_hidden FROM posts p JOIN topics t ON t.id=p.tid JOIN users u ON u.id=p.uid WHERE p.id=$1 AND p.pending FOR UPDATE OF t,p`, pid)
	tid, cid, uid := p["tid"].(int64), p["cid"].(int64), p["uid"].(int64)
	root := p["root"].(bool)
	r.exec("UPDATE posts SET pending=false,hidden=$2 WHERE id=$1", pid, !accept)
	if !accept {
		if root {
			r.exec("UPDATE posts SET hidden=false WHERE id=$1", pid)
		}
		return
	}
	if root {
		r.exec("UPDATE topics SET hidden=false,active=now() WHERE id=$1", tid)
	} else {
		if p["topic_hidden"] == true {
			denied()
		}
		r.exec("UPDATE topics SET replies=replies+1,active=now() WHERE id=$1", tid)
	}
	r.publishNotice(tid, pid, cid, uid, p["body"].(string), root, r.public[cid], p["role"] == "bot")
}
func (r *request) rate(t, p M) {
	r.open(t)
	if p["uid"] == r.uid || !((t["kind"] == "suggestion" && p["root"] == true) || (t["kind"] == "question" && p["root"] == false)) {
		denied()
	}
	w, err := strconv.Atoi(r.PostFormValue("weight"))
	if err != nil || (w != -1 && w != 1) {
		invalid()
	}
	r.exec("INSERT INTO ratings(pid,uid,weight) VALUES($1,$2,$3) ON CONFLICT(pid,uid) DO UPDATE SET weight=excluded.weight", p["id"], r.uid, w)
	score := r.id("SELECT coalesce(sum(weight),0) FROM ratings WHERE pid=$1", p["id"])
	r.exec("UPDATE posts SET score=$2 WHERE id=$1", p["id"], score)
	if p["root"] == true {
		r.exec("UPDATE topics SET score=$2 WHERE id=$1", t["id"], score)
	}
}
func preferences(r *request) {
	r.require()
	site := r.val("website", 0, 250)
	if site != "" {
		httpsLink(site)
	}
	r.filterText(r.val("signature", 0, 240))
	r.tx(func() {
		r.saveFields()
		if r.flag("weekly-form") {
			if r.flag("weekly") {
				if r.Mailer == nil {
					denied()
				}
				if r.exec("INSERT INTO digest_preferences(uid,english) SELECT id,$2 FROM users WHERE id=$1 AND verified AND NOT banned ON CONFLICT(uid) DO UPDATE SET english=excluded.english", r.uid, r.en) == 0 {
					denied()
				}
			} else {
				r.exec("DELETE FROM digest_preferences WHERE uid=$1", r.uid)
			}
		}
		if r.flag("privacy-form") {
			r.exec("UPDATE users SET private_profile=$1 WHERE id=$2", r.flag("private"), r.uid)
		}
		r.exec("UPDATE users SET signature=$2,website=$3,allow_dm=$4,auto_watch=$5,mention_alerts=$6 WHERE id=$1", r.uid, r.val("signature", 0, 240), site, r.flag("dm"), r.flag("auto"), r.flag("mentions"))
	})
	r.redirect("/account")
}
func httpsLink(s string) {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		invalid()
	}
}
func (r *request) flag(k string) bool { return r.PostFormValue(k) == "on" }
func relation(r *request) {
	r.require()
	id := r.pathID()
	if id == r.uid {
		invalid()
	}
	if r.flag("remove") {
		kind := allowed(r.PostFormValue("kind"), []string{"ignore", "block"})
		r.exec("DELETE FROM relations WHERE uid=$1 AND other=$2 AND kind=$3", r.uid, id, kind)
		r.redirect("/privacy")
		return
	}
	r.id("SELECT id FROM users WHERE id=$1 AND listed AND NOT banned", id)
	kind := allowed(r.PostFormValue("kind"), []string{"follow", "ignore", "block"})
	r.tx(func() {
		r.exec("SELECT pg_advisory_xact_lock(hashtextextended('pair:'||least($1::bigint,$2::bigint)::text||':'||greatest($1::bigint,$2::bigint)::text,0))", r.uid, id)
		if kind != "follow" && r.one("SELECT role FROM users WHERE id=$1 FOR SHARE", id)["role"] == "admin" {
			denied()
		}
		if kind == "follow" && r.id("SELECT count(*) FROM relations WHERE uid=$1 AND other=$2 AND kind='block'", id, r.uid) > 0 {
			denied()
		}
		if kind == "block" {
			r.exec("DELETE FROM relations WHERE uid=$1 AND other=$2 AND kind='follow'", id, r.uid)
		}
		if r.exec("DELETE FROM relations WHERE uid=$1 AND other=$2 AND kind=$3", r.uid, id, kind) == 0 {
			r.exec("INSERT INTO relations VALUES($1,$2,$3) ON CONFLICT(uid,other) DO UPDATE SET kind=excluded.kind", r.uid, id, kind)
		}
	})
	r.back()
}
func watchCategory(r *request) {
	r.require()
	id := r.pathID()
	if _, ok := r.openIDs[id]; !ok {
		missing()
	}
	if r.exec("DELETE FROM category_watches WHERE uid=$1 AND cid=$2", r.uid, id) == 0 {
		r.exec("INSERT INTO category_watches VALUES($1,$2) ON CONFLICT DO NOTHING", r.uid, id)
	}
	r.back()
}
func discover(r *request) {
	r.data["Searches"] = r.rows(r.library().Query("activity", "collections"), r.uid)
	mode := r.URL.Query().Get("mode")
	sql := r.library().Query("activity", "events")
	if mode == "following" {
		r.require()
		sql += " AND EXISTS(SELECT FROM relations WHERE uid=$2 AND other=p.uid AND kind='follow')"
	}
	if before := num(r.URL.Query().Get("before")); before > 0 {
		sql += fmt.Sprintf(" AND p.id<%d", before)
	}
	size := r.library().Rule("activity", "pageSize", 30)
	items := r.rows(sql+fmt.Sprintf(" ORDER BY p.id DESC LIMIT %d", size+1), r.scope, r.uid)
	if len(items) > size {
		r.data["Older"] = queryURL(r.URL.RequestURI(), "before", fmt.Sprint(items[size-1]["id"]))
		items = items[:size]
	}
	r.data["Activity"] = items
	r.data["Following"] = mode == "following"
	r.render("activity", r.tr("تازه‌های انجمن", "Latest activity"))
}
