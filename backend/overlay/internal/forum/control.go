package forum

import (
	"broka/internal/library"
	"broka/web"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"
)

func (r *request) library() library.Panel {
	return library.Panel{Runtime: &r.packages, Templates: r.App.tpl, Standalone: r.MessengerOnly, DB: r.DB, Admin: r.admin, UID: r.uid, Config: r.data["Config"].(M)}
}
func guard(n int) {
	if n != 0 {
		fail(n, "دسترسی، تنظیمات و مشخصات فایل را بررسی کنید.", "Check permissions, configuration and file details.")
	}
}
func mediaDesk(r *request) {
	if r.Method == "POST" {
		r.require()
		r.limit("recording", r.library().Rule("player", "writes", 12))
		if r.PostFormValue("action") != "remove" {
			r.writable()
		}
		guard(r.library().Change(r.Context, r.Request))
		r.redirect("/sound")
		return
	}
	guard(r.library().List(r.Context, r.data, r.URL.Query().Get("id")))
	r.render("sound", r.tr("رسانه و آهنگ پروفایل", "Media & profile song"))
}
func mediaPlay(r *request) {
	r.limit("play", r.library().Rule("player", "plays", 180))
	guard(r.library().Play(r.Context, r.w, r.Request))
}
func extensionFile(r *request) {
	guard(r.library().Asset(r.Context, r.w, r.PathValue("addon"), r.PathValue("file")))
}
func extensions(r *request) {
	r.adminOnly()
	if r.Method == "POST" {
		if r.PostFormValue("action") == "interface" {
			labels, e := library.Labels(r.val("labels", 0, 32000))
			if e != nil {
				invalid()
			}
			for k, v := range labels {
				if strings.HasPrefix(k, "icon.") && (!slices.Contains(symbols, k[5:]) || !slices.Contains(symbols, v)) {
					invalid()
				}
			}
			r.tx(func() {
				r.exec("UPDATE config SET revision=revision+1,interface_labels=$1,directory_members=$2", labels, r.flag("members"))
				r.audit("interface", 0)
			})
			r.redirect("/admin?section=interface&saved=1")
			return
		}
		guard(r.library().Manage(r.Context, r.Request))
		if r.MessengerOnly {
			r.redirect("/extensions?saved=1")
		} else {
			r.redirect("/admin?section=extensions&saved=1")
		}
		return
	}
	if !r.MessengerOnly {
		r.redirect("/admin?section=extensions")
		return
	}
	r.data["DeskURL"] = "/extensions?tab=packages"
	r.library().Management(r.Context, r.data, r.URL.Query().Has("refresh"))
	r.render("extensions", "GitHub · Broka")
}

var symbols = func() []string {
	b, e := web.FS.ReadFile("static/icons.svg")
	check(e)
	var out []string
	for _, m := range regexp.MustCompile(`<symbol id="([a-z0-9-]+)"`).FindAllSubmatch(b, -1) {
		out = append(out, string(m[1]))
	}
	sort.Strings(out)
	return out
}()

func (r *request) dashboard(section string) {
	d := r.data
	d["Saved"] = r.URL.Query().Has("saved")
	switch section {
	case "extensions":
		d["DeskURL"] = "/admin?section=extensions"
		r.library().Management(r.Context, d, r.URL.Query().Has("refresh"))
	case "interface":
		d["Icons"] = symbols
		b, e := json.MarshalIndent(d["Config"].(M)["interface_labels"], "", "  ")
		check(e)
		d["Labels"] = string(b)
	case "overview":
		d["Recent"] = r.rows("SELECT a.action,a.target,a.at,u.name FROM audit a JOIN users u ON u.id=a.uid ORDER BY a.id DESC LIMIT 6")
		d["Series"] = r.rows(`SELECT day, (SELECT count(*) FROM posts WHERE NOT hidden AND created>=day AND created<day+interval '1 day') AS posts,(SELECT count(*) FROM users WHERE joined>=day AND joined<day+interval '1 day') AS joined FROM generate_series(current_date-6,current_date,interval '1 day') day ORDER BY day`)
		top := int64(1)
		for _, row := range d["Series"].([]M) {
			top = max(top, row["posts"].(int64), row["joined"].(int64))
		}
		d["Peak"] = top
		d["Ops"] = r.one("SELECT (SELECT count(*) FROM posts WHERE pending) AS pending,0::bigint AS failures,(SELECT count(*) FROM addons) AS addons,(SELECT count(*) FROM categories) AS forums")
		d["TLS"] = strings.HasPrefix(r.Base, "https://")
		d["MFAReady"] = len(r.MFAKey) == 32
	}
}
func privacy(r *request) {
	r.require()
	if r.Method == "POST" {
		r.limit("privacy", 16)
		switch r.PostFormValue("action") {
		case "privacy":
			r.exec("UPDATE users SET private_profile=$2,profile_members=$3,directory=$4,activity_visible=$5,photo_members=$6,allow_dm=$7,contacts_only=$8,allow_invite=$9,quiet_reading=$10 WHERE id=$1", r.uid, r.flag("private"), r.flag("members"), r.flag("discover"), r.flag("activity"), r.flag("photo"), r.flag("dm"), r.flag("contacts"), r.flag("invite"), r.flag("quiet"))
		case "clear":
			r.tx(func() {
				for _, table := range []string{"progress", "collections", "digest_preferences", "notices"} {
					r.exec("DELETE FROM "+table+" WHERE uid=$1", r.uid)
				}
			})
		case "unblock":
			r.exec("DELETE FROM relations WHERE uid=$1 AND other=$2 AND kind='ignore'", r.uid, num(r.PostFormValue("other")))
		case "export":
			r.limit("export-data", 3)
			me := r.one("SELECT name,email,bio,signature,website,joined,private_profile,profile_members,directory,activity_visible,photo_members,allow_dm,contacts_only,allow_invite,quiet_reading FROM users WHERE id=$1", r.uid)
			out := M{"profile": me, "media": r.rows("SELECT title,mime,audience,profile,created FROM recordings WHERE owner=$1", r.uid)}
			if !r.MessengerOnly {
				out["plugins"] = r.rows("SELECT package,data,updated FROM package_state WHERE uid=$1 ORDER BY package", r.uid)
				out["collections"] = r.rows("SELECT title,query,shared FROM collections WHERE uid=$1", r.uid)
				out["posts"] = r.rows("SELECT p.id,p.body,p.created,p.tid FROM posts p JOIN topics t ON t.id=p.tid WHERE p.uid=$1 AND t.cid=ANY($2::bigint[]) AND NOT t.hidden AND NOT p.hidden ORDER BY p.id DESC LIMIT 500", r.uid, r.scope)
			}
			r.w.Header().Set("Content-Disposition", "attachment; filename=broka-account.json")
			writeJSON(r, out)
			return
		case "samples", "rhythm", "lab-transfer":
			if r.MessengerOnly || r.data["LabURL"] == nil || !r.flag("review") {
				denied()
			}
			ids := []int64{}
			for _, s := range r.PostForm["sample"] {
				ids = append(ids, num(s))
			}
			if len(ids) == 0 || len(ids) > r.library().Rule("lab", "count", 30) {
				invalid()
			}
			if r.PostFormValue("action") == "lab-transfer" {
				r.transferSelection(ids)
				break
			}
			if r.PostFormValue("action") == "rhythm" {
				counts := [5]int{}
				for _, row := range r.samples() {
					if slices.Contains(ids, row["id"].(int64)) {
						counts[row["slot"].(int32)]++
						if row["root"] == true {
							counts[4]++
						}
					}
				}
				r.w.Header().Set("Content-Disposition", "attachment; filename=rhythm.json")
				writeJSON(r, counts)
				return
			}
			r.w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			r.w.Header().Set("Content-Disposition", "attachment; filename=selected.txt")
			for _, row := range r.samples() {
				if slices.Contains(ids, row["id"].(int64)) {
					r.w.Write([]byte(row["body"].(string) + "\n"))
				}
			}
			return
		default:
			invalid()
		}
		r.redirect("/privacy?saved=1")
		return
	}
	r.data["Saved"] = r.URL.Query().Has("saved")
	r.data["Privacy"] = r.one("SELECT private_profile,profile_members,directory,activity_visible,photo_members,allow_dm,contacts_only,allow_invite,quiet_reading FROM users WHERE id=$1", r.uid)
	r.data["Blocked"] = r.rows("SELECT u.id,u.name FROM relations l JOIN users u ON u.id=l.other WHERE l.uid=$1 AND l.kind='ignore' ORDER BY u.name LIMIT 200", r.uid)
	if !r.MessengerOnly && r.data["LabURL"] != nil && r.URL.Query().Has("lab") {
		r.data["Samples"] = r.samples()
		r.data["Review"] = true
	}
	r.data["Restrictions"] = r.rows("SELECT u.id,u.name,r.kind FROM relations r JOIN users u ON u.id=r.other WHERE r.uid=$1 AND r.kind IN ('ignore','block') ORDER BY r.kind,lower(u.name) LIMIT 101 OFFSET $2", r.uid, (page(r)-1)*100)
	pagination(r, len(r.data["Restrictions"].([]M)) > 100)
	if len(r.data["Restrictions"].([]M)) > 100 {
		r.data["Restrictions"] = r.data["Restrictions"].([]M)[:100]
	}
	r.render("privacy", r.tr("حریم خصوصی و داده‌ها", "Privacy & data"))
}
func (r *request) samples() []M {
	ids := []int64{}
	for id, isPublic := range r.public {
		if isPublic {
			ids = append(ids, id)
		}
	}
	return r.rows("SELECT p.id,p.body,p.root,(extract(hour FROM p.created AT TIME ZONE 'UTC')::int/6) AS slot FROM posts p JOIN topics t ON t.id=p.tid WHERE p.uid=$1 AND t.cid=ANY($2::bigint[]) AND NOT t.hidden AND NOT p.hidden AND NOT p.pending ORDER BY p.id DESC LIMIT $3", r.uid, ids, r.library().Rule("lab", "count", 30))
}
func iconsFor(html string, labels map[string]any) string {
	for k, item := range labels {
		v, ok := item.(string)
		if ok && strings.HasPrefix(k, "icon.") && slices.Contains(symbols, v) && slices.Contains(symbols, k[5:]) {
			html = strings.ReplaceAll(html, `<use href="/static/icons.svg#`+k[5:]+`"`, `<use href="/static/icons.svg#`+v+`"`)
		}
	}
	return html
}
