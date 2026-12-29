package forum

import (
	"broka/internal/platform"
	"time"
)

func (r *request) localize() {
	c := r.data["Config"].(M)
	d := platform.Parse(c["display"].(string))
	d.Accent = c["accent"].(string)
	d.Density = c["density"].(string)
	personal := platform.FromCookie(r.cookie("display"))
	if r.uid != 0 && !r.bot {
		personal = platform.Parse(r.data["Me"].(M)["display"].(string))
	}
	if personal.Code == "" && platform.Packs[r.cookie("lang")].Code != "" {
		personal.Code = r.cookie("lang")
	}
	if lang := r.URL.Query().Get("lang"); r.Method == "GET" && platform.Packs[lang].Code != "" {
		personal.Code = lang
	}
	r.loc = platform.Resolve(d, personal)
	r.loc.Configure(c)
	r.en = r.loc.Code != "fa"
	r.data["Defaults"] = platform.Resolve(d, platform.Display{})
	r.data["Custom"] = personal
	r.data["L"] = r.loc
	r.data["Site"] = r.tr(c["site_fa"].(string), c["site_en"].(string))
	r.data["BlogURL"] = r.BlogURL
}
func display(r *request) {
	if r.Method == "GET" {
		r.render("display", r.tr("زبان و نمایش", "Language and display"))
		return
	}
	d := platform.Form(r.Request)
	if r.flag("reset") {
		d = platform.Display{}
	}
	if !d.Valid() {
		invalid()
	}
	r.saveDisplay(d)
	r.redirect("/display")
}
func (r *request) saveDisplay(d platform.Display) {
	if r.uid != 0 {
		r.exec("UPDATE users SET display=$2 WHERE id=$1", r.uid, d.JSON())
	}
	r.set("display", d.Cookie(), 31536000)
	r.set("lang", d.Code, 31536000)
}
func (r *request) studio() {
	r.adminOnly()
	r.identityPanel()
	d := r.data
	d["Services"] = r.one(`SELECT
 (SELECT count(*) FROM sessions WHERE expires>now()) AS sessions,
 (SELECT count(*) FROM factors WHERE enabled) AS factors,
 (SELECT count(*) FROM fanout) AS fanout,
 (SELECT count(*) FROM deliveries WHERE state='failed') AS failures,
 (SELECT count(*) FROM blog_links WHERE NOT withdrawn AND tid IS NOT NULL) AS links,
 (SELECT count(*) FROM posts WHERE pending) AS pending,
 0 AS messages`)
	d["SyncReady"] = r.SyncKey != "" && r.BlogURL != ""
	d["FactorReady"] = len(r.MFAKey) == 32
	d["PushReady"] = r.PushPublic != ""
	d["Now"] = time.Now()
}
func (r *request) studioAction(act string, id int64) {
	switch act {
	case "logo":
		if r.flag("clear") {
			r.exec("DELETE FROM forum_logo")
			break
		}
		body, e := platform.Image(r.Context, r.Request, "logo", true)
		if e != nil || body == nil {
			invalid()
		}
		r.exec("INSERT INTO forum_logo(body) VALUES($1) ON CONFLICT(singleton) DO UPDATE SET body=excluded.body", body)
	case "favicon":
		if r.flag("clear") {
			r.exec("DELETE FROM forum_favicon")
			break
		}
		body, e := platform.Image(r.Context, r.Request, "favicon", true)
		if e != nil || body == nil {
			invalid()
		}
		r.exec("INSERT INTO forum_favicon(body) VALUES($1) ON CONFLICT(singleton) DO UPDATE SET body=excluded.body", body)
	case "branding":
		r.exec(`UPDATE config SET site_fa=$1,site_en=$2,welcome_fa=$3,welcome_en=$4,intro_fa=$5,intro_en=$6,hide_banner=$7`, r.val("site_fa", 1, 30), r.val("site_en", 1, 35), r.val("welcome_fa", 1, 80), r.val("welcome_en", 1, 80), r.val("intro_fa", 1, 180), r.val("intro_en", 1, 180), r.flag("hide_banner"))
	case "defaults":
		d := platform.Form(r.Request)
		if !d.Valid() {
			invalid()
		}
		c := r.data["Config"].(M)
		if d.Accent == "" {
			d.Accent = c["accent"].(string)
		}
		if d.Density == "" {
			d.Density = c["density"].(string)
		}
		r.exec("UPDATE config SET display=$1,accent=$2,density=$3", d.JSON(), d.Accent, d.Density)
	case "services":
		cid := num(r.PostFormValue("category"))
		on := r.flag("blog")
		if on && (r.SyncKey == "" || r.BlogURL == "" || !r.public[cid] || r.id("SELECT count(*) FROM category_scope(0,0) WHERE public AND writable AND cid=$1", cid) != 1) {
			invalid()
		}
		if r.has("bridge") {
			r.exec("UPDATE config SET blog_enabled=$1,blog_category=nullif($2::bigint,0)", on, cid)
		}
	case "channel":
		missing()
	}
}

func logo(r *request) {
	q := "SELECT body FROM forum_logo"
	if r.URL.Path == "/favicon.png" {
		q = "SELECT body FROM forum_favicon"
	}
	img := r.one(q)
	r.w.Header().Set("Content-Type", "image/png")
	r.w.Write(img["body"].([]byte))
}
