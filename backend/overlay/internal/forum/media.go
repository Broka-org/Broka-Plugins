package forum

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

func gallery(r *request) {
	before := num(r.URL.Query().Get("before"))
	if before == 0 {
		before = 1 << 62
	}
	images := r.rows(r.library().Query("gallery", "pictures"), r.scope, before)
	size := r.library().Rule("gallery", "pageSize", 24)
	if len(images) > size {
		r.data["Older"] = fmt.Sprintf("/gallery?before=%d", images[size-1]["id"])
		images = images[:size]
	}
	r.data["Images"] = images
	r.render("gallery", r.tr("نگارخانهٔ انجمن", "Community gallery"))
}
func media(r *request) {
	m := r.one(`SELECT m.picture,m.object_key FROM media m JOIN posts p ON m.pid=p.id JOIN topics t ON t.id=p.tid JOIN categories c ON c.id=t.cid WHERE ((`+visible+`AND NOT p.hidden) OR ($3 AND p.pending)) AND m.id=$2`, r.scope, r.pathID(), r.level == 2)
	if m["picture"] == nil {
		guard(r.library().CloudImage(r.w, r.Request, m))
		return
	}
	r.w.Header().Set("Content-Type", "image/jpeg")
	r.w.Write(m["picture"].([]byte))
}
func resourceLibrary(r *request) {
	items := r.rows(r.library().Query("resources", "catalog"), r.scope, (page(r)-1)*24)
	pagination(r, len(items) > 24)
	r.data["Resources"] = items[:min(24, len(items))]
	r.render("library", r.tr("کتابخانهٔ منابع", "Resources"))
}
func (r *request) resourceInfo(t M) {
	rid := t["resource"]
	r.data["CanRelease"] = r.data["CanWrite"] == true && (r.level == 2 || r.uid == t["uid"]) && (r.level == 2 || r.data["Config"].(M)["review_mode"] == "off")
	if rid == nil {
		return
	}
	r.data["MayReview"] = r.uid > 0 && !r.pending()
	r.data["Releases"] = r.rows(r.library().Query("resources", "releases"), rid)
	r.data["Reviews"] = r.rows(r.library().Query("resources", "reviews"), rid)
}
func resourceAction(r *request) {
	r.writable()
	r.limit("resources", r.library().Rule("resources", "changes", 10))
	tid := r.pathID()
	r.tx(func() {
		t := r.getTopic(tid)
		r.open(t)
		if r.level < 2 && r.pending() {
			denied()
		}
		if r.PostFormValue("action") == "review" {
			if r.uid == t["uid"] {
				denied()
			}
			stars := num(r.PostFormValue("stars"))
			if stars == 0 || stars > 5 {
				invalid()
			}
			body := r.val("review", 3, 500)
			r.filterText(body)
			if r.exec(`INSERT INTO reviews(rid,uid,stars,body) SELECT id,$2,$3,$4 FROM resources WHERE tid=$1 ON CONFLICT(rid,uid) DO UPDATE SET stars=excluded.stars,body=excluded.body,updated=now()`, tid, r.uid, stars, body) == 0 {
				missing()
			}
			return
		}
		if r.PostFormValue("action") != "release" {
			invalid()
		}
		if r.level < 2 && (t["uid"] != r.uid || r.data["Config"].(M)["review_mode"] != "off") {
			denied()
		}
		f, h, err := r.FormFile("file")
		if err != nil {
			invalid()
		}
		defer f.Close()
		if h.Size == 0 || h.Size > 3<<20 {
			invalid()
		}
		b, e := io.ReadAll(f)
		check(e)
		ext := "txt"
		if bytes.HasPrefix(b, []byte("%PDF-")) {
			ext = "pdf"
		} else if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 || !strings.HasSuffix(strings.ToLower(h.Filename), ".txt") {
			invalid()
		}
		r.id("SELECT id FROM users WHERE id=$1 FOR UPDATE", r.uid)
		r.checkUpload("release."+ext, h.Size, r.id("SELECT upload_used($1)", r.uid), r.rules())
		version, notes := r.val("version", 1, 40), r.val("notes", 2, 800)
		r.filterText(version + " " + notes)
		rid := r.id("INSERT INTO resources(tid) VALUES($1) ON CONFLICT(tid) DO UPDATE SET tid=excluded.tid RETURNING id", tid)
		r.exec("INSERT INTO releases(rid,uid,version,notes,ext,asset) VALUES($1,$2,$3,$4,$5,$6)", rid, r.uid, version, notes, ext, b)
		r.audit("resource", rid)
	})
	r.redirect(link(tid) + "#resources")
}
func download(r *request) {
	rev := r.pathID()
	file := r.one(`SELECT v.rid,v.ext,v.asset FROM releases v JOIN resources a ON a.id=v.rid JOIN topics t ON t.id=a.tid JOIN categories c ON c.id=t.cid WHERE`+visible+"AND v.id=$2", r.scope, rev)
	if r.Method == "GET" {
		r.exec("UPDATE resources SET downloads=downloads+1 WHERE id=$1", file["rid"])
	}
	r.w.Header().Set("Content-Type", "application/octet-stream")
	r.w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="broka-%d.%s"`, rev, file["ext"]))
	r.w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	r.w.Write(file["asset"].([]byte))
}
