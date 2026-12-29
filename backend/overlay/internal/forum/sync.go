package forum

import (
	"broka/internal/exchange"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (a *App) syncArticle(w http.ResponseWriter, q *http.Request) {
	ctx, cancel := context.WithTimeout(q.Context(), 8*time.Second)
	defer cancel()
	r := &request{App: a, Context: ctx, Request: q, w: w, db: a.DB, data: M{}, en: true}
	defer r.recover()
	if !exchange.SafeURL(a.BlogURL) || a.SyncKey == "" {
		missing()
	}
	body, e := io.ReadAll(http.MaxBytesReader(w, q.Body, 16384))
	if e != nil || !exchange.Verify(q, a.SyncKey, body) {
		denied()
	}
	var art exchange.Article
	if json.Unmarshal(body, &art) != nil || !art.Valid() {
		invalid()
	}
	var result exchange.Result
	r.tx(func() {
		cfg := r.one("SELECT blog_enabled,blog_category,blog_author,readonly FROM config FOR UPDATE")
		if (!art.Withdraw && cfg["blog_enabled"] != true) || cfg["readonly"] == true {
			denied()
		}
		source := strings.TrimSuffix(a.BlogURL, "/") + "/p/" + url.PathEscape(art.Slug)
		r.exec("INSERT INTO blog_links(article,revision,source_url) VALUES($1,0,'') ON CONFLICT DO NOTHING", art.Key)
		x := r.one("SELECT revision,coalesce(tid,0) AS tid,withdrawn FROM blog_links WHERE article=$1 FOR UPDATE", art.Key)
		tid := x["tid"].(int64)
		if art.Revision > x["revision"].(int64) {
			if art.Withdraw {
				// Only reverse a hide that this connector performed itself.
				autoHidden := x["withdrawn"].(bool)
				if tid != 0 && r.exec("UPDATE topics SET hidden=true WHERE id=$1 AND NOT hidden", tid) == 1 {
					autoHidden = true
				}
				r.exec("UPDATE blog_links SET withdrawn=$3,revision=$2 WHERE article=$1", art.Key, art.Revision, autoHidden)
				return
			}
			cid := cfg["blog_category"]
			if cid == nil || r.id("SELECT count(*) FROM category_scope(0,0) WHERE public AND writable AND cid=$1", cid) != 1 {
				denied()
			}
			if cfg["blog_author"] == nil {
				id := r.id("INSERT INTO users(name,role,listed) VALUES($1,'bot',false) RETURNING id", "Broka Blog "+random()[:6])
				r.exec("UPDATE config SET blog_author=$1", id)
				cfg["blog_author"] = id
			}
			who := r.id("SELECT id FROM users WHERE id=$1 AND role='bot' AND NOT banned", cfg["blog_author"])
			text := art.Summary + "\n\n[↗ Broka Blog](" + source + ")"
			if tid == 0 {
				tid = r.id("INSERT INTO topics(cid,uid,title,tags,prefix) VALUES($1,$2,$3,ARRAY['Blog'],'Blog') RETURNING id", cid, who, art.Title)
				r.exec("INSERT INTO posts(tid,uid,root,body) VALUES($1,$2,true,$3)", tid, who, text)
			} else {
				// A private move, manual hide or lock is a moderator decision.
				r.id(`UPDATE topics SET title=$2,hidden=false,active=now() WHERE id=$1 AND uid=$3 AND NOT locked AND (NOT hidden OR $4)
     AND cid IN (SELECT cid FROM category_scope(0,0) WHERE public AND writable) RETURNING id`, tid, art.Title, who, x["withdrawn"])
				r.exec("UPDATE posts SET body=$2,edited=now() WHERE tid=$1 AND root AND uid=$3", tid, text, who)
			}
			r.exec("UPDATE blog_links SET tid=$2,revision=$3,withdrawn=false,source_url=$4 WHERE article=$1", art.Key, tid, art.Revision, source)
			r.exec("INSERT INTO audit(uid,action,target) VALUES($1,'blog-sync',$2)", who, tid)
		}
		if tid > 0 {
			row := r.rows("SELECT replies FROM topics WHERE id=$1 AND NOT hidden AND cid IN(SELECT id FROM public_categories)", tid)
			if len(row) > 0 {
				result.Topic = tid
				result.Replies = int(row[0]["replies"].(int32))
			}
		}
	})
	writeJSON(r, result)
}
