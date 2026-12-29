package forum

import (
	"net/url"
	"strings"
)

// Saved searches store a filter expression, never a result set or an arbitrary URL.
// The destination rechecks permissions for each viewer every time.
func searchFilters(source string) string {
	u, err := url.ParseRequestURI(source)
	if err != nil || u.Path != "/" || u.Host != "" || u.IsAbs() {
		return ""
	}
	q := u.Query()
	out := url.Values{}
	for _, key := range strings.Fields("category author tag tab q kind prefix by minimum after featured titles period poll") {
		if v := strings.TrimSpace(q.Get(key)); v != "" && len(v) <= 400 {
			out.Set(key, v)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return "/?" + out.Encode()
}
func collection(r *request) {
	r.require()
	if r.flag("remove") {
		if r.exec("DELETE FROM collections WHERE id=$1 AND (uid=$2 OR (shared AND $3))", num(r.PostFormValue("id")), r.uid, r.admin) == 0 {
			missing()
		}
	} else {
		search := searchFilters(r.val("source", 1, 2048))
		if search == "" {
			invalid()
		}
		shared := r.flag("shared")
		if shared {
			r.adminOnly()
		}
		r.tx(func() {
			r.id("SELECT id FROM users WHERE id=$1 FOR UPDATE", r.uid)
			if r.id("SELECT count(*) FROM collections WHERE uid=$1", r.uid) >= 50 {
				invalid()
			}
			r.exec("INSERT INTO collections(uid,title,query,shared) VALUES($1,$2,$3,$4)", r.uid, r.val("title", 1, 70), search, shared)
		})
	}
	r.redirect("/activity#collections")
}

// cleanSpam runs inside the existing staff transaction. Lock topics in ID order,
// and keep the exact set of affected rows so undo cannot unhide unrelated content.
func (r *request) cleanSpam(uid int64) int64 {
	days := num(r.PostFormValue("days"))
	if uid == r.uid || days != 1 && days != 7 && days != 30 {
		invalid()
	}
	r.id("SELECT id FROM users WHERE id=$1 AND role='member' AND name=$2 FOR UPDATE", uid, r.val("confirm", 2, 40))
	r.exec("UPDATE users SET banned=true WHERE id=$1", uid)
	r.exec("DELETE FROM sessions WHERE uid=$1", uid)
	r.exec("DELETE FROM challenges WHERE uid=$1", uid)
	r.exec("DELETE FROM resets WHERE uid=$1", uid)
	r.exec(`SELECT t.id FROM topics t WHERE t.id IN(SELECT tid FROM posts WHERE uid=$1 AND NOT hidden AND created>=now()-$2::int*interval '1 day') ORDER BY t.id FOR UPDATE`, uid, days)
	batch := r.id(`INSERT INTO spam_batches(actor,target,topics,replies,solutions)
 WITH affected AS (
 SELECT p.id,p.tid,p.root,t.answer=p.id AS solved FROM posts p JOIN topics t ON t.id=p.tid
 WHERE NOT t.hidden AND NOT p.hidden AND p.uid=$2 AND p.created>=now()-$3::int*interval '1 day')
 SELECT $1,$2,ARRAY(SELECT tid FROM affected WHERE root),
 ARRAY(SELECT id FROM affected WHERE NOT root), ARRAY(SELECT id FROM affected WHERE solved) RETURNING id`, r.uid, uid, days)
	r.exec("UPDATE topics SET hidden=true WHERE id=ANY(ARRAY(SELECT unnest(topics) FROM spam_batches WHERE id=$1))", batch)
	r.exec(`WITH changed AS (
 UPDATE posts SET hidden=true WHERE id=ANY(ARRAY(SELECT unnest(replies) FROM spam_batches WHERE id=$1)) AND NOT hidden RETURNING id,tid)
 UPDATE topics t SET replies=t.replies-x.n,answer=CASE WHEN t.answer=ANY(x.ids) THEN null ELSE t.answer END
 FROM (SELECT tid,count(*) AS n,array_agg(id) AS ids FROM changed GROUP BY tid) x WHERE t.id=x.tid`, batch)
	return batch
}
func (r *request) undoSpam(batch int64) {
	r.id("UPDATE spam_batches SET undone=now() WHERE id=$1 AND undone IS NULL RETURNING id", batch)
	r.exec(`SELECT id FROM topics WHERE id IN (SELECT unnest(topics) FROM spam_batches WHERE id=$1 UNION SELECT tid FROM posts WHERE id IN (SELECT unnest(replies) FROM spam_batches WHERE id=$1)) ORDER BY id FOR UPDATE`, batch)
	r.exec("UPDATE topics SET hidden=false WHERE id IN (SELECT unnest(topics) FROM spam_batches WHERE id=$1)", batch)
	r.exec(`WITH changed AS (
 UPDATE posts SET hidden=false WHERE id IN (SELECT unnest(replies) FROM spam_batches WHERE id=$1) AND hidden AND NOT pending RETURNING id,tid)
 UPDATE topics t SET replies=t.replies+x.n,answer=coalesce(t.answer,x.solution)
 FROM (SELECT tid,count(*) AS n,max(id) FILTER(WHERE id IN (SELECT unnest(solutions) FROM spam_batches WHERE id=$1)) AS solution FROM changed GROUP BY tid) x WHERE t.id=x.tid`, batch)
}
