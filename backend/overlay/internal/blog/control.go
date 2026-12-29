package blog

import (
	"broka/internal/library"
	"encoding/json"
	"net/http"
)

func (p *page) library() library.Panel {
	return library.Panel{Runtime: &p.packages, Templates: p.App.tpl, DB: p.DB, Blog: true, Prefix: p.prefix, Admin: p.admin, UID: p.user, Config: p.d["Config"].(data)}
}
func guard(n int) {
	if n != 0 {
		panic(n)
	}
}
func mediaDesk(p *page) {
	if p.Method == "POST" {
		check(p.user > 0, 401)
		p.limit("media", int64(p.library().Rule("player", "writes", 12)))
		guard(p.library().Change(p.Context(), p.Request))
		http.Redirect(p.w, p.Request, p.prefix+"/sound", 303)
		return
	}
	guard(p.library().List(p.Context(), p.d, p.URL.Query().Get("id")))
	p.render("sound", p.l.T("رسانه و آهنگ پروفایل", "Media & profile song"))
}
func mediaPlay(p *page) {
	p.limit("play", int64(p.library().Rule("player", "plays", 180)))
	guard(p.library().Play(p.Context(), p.w, p.Request))
}
func extensionFile(p *page) {
	guard(p.library().Asset(p.Context(), p.w, p.PathValue("addon"), p.PathValue("file")))
}
func extensions(p *page) {
	check(p.admin, 403)
	if p.Method == "POST" {
		if p.PostFormValue("action") == "interface" {
			labels, e := library.Labels(p.val("labels", 0, 32000))
			check(e == nil, 422)
			p.exec("UPDATE blog_settings SET interface_labels=$1", labels)
			p.exec("INSERT INTO blog_audit(uid,action,target) VALUES($1,'interface',0)", p.user)
		} else {
			guard(p.library().Manage(p.Context(), p.Request))
		}
		http.Redirect(p.w, p.Request, p.prefix+"/extensions?saved=1", 303)
		return
	}
	b, e := json.MarshalIndent(p.d["Config"].(data)["interface_labels"], "", "  ")
	must(e)
	p.d["Labels"] = string(b)
	p.d["Saved"] = p.URL.Query().Has("saved")
	p.d["DeskURL"] = p.prefix + "/extensions?tab=packages"
	p.library().Management(p.Context(), p.d, p.URL.Query().Has("refresh"))
	p.render("extensions", "GitHub · Broka")
}
func privacy(p *page) {
	check(p.user > 0, 401)
	if p.Method == "POST" {
		switch p.PostFormValue("action") {
		case "logout-others":
			p.exec("DELETE FROM blog_sessions WHERE uid=$1 AND token<>$2", p.user, hash(p.cookie("session")))
			http.Redirect(p.w, p.Request, p.prefix+"/privacy", 303)
			return
		case "export":
			p.limit("export", 3)
			out := data{"profile": p.one("SELECT name,email,display FROM blog_people WHERE id=$1", p.user), "media": p.rows("SELECT title,mime,audience,created FROM blog_recordings WHERE owner=$1", p.user), "articles": p.rows("SELECT title,body,slug,published FROM blog_articles WHERE uid=$1 ORDER BY id DESC LIMIT 100", p.user)}
			out["plugins"] = p.rows("SELECT package,data,updated FROM blog_package_state WHERE uid=$1 ORDER BY package", p.user)
			p.w.Header().Set("Content-Disposition", "attachment; filename=broka-blog.json")
			p.w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(p.w).Encode(out)
			return
		default:
			panic(422)
		}
	}
	p.d["Sessions"] = p.one("SELECT count(*) AS count FROM blog_sessions WHERE uid=$1 AND expires>now()", p.user)
	p.render("privacy", p.l.T("حریم خصوصی و داده‌ها", "Privacy & data"))
}
