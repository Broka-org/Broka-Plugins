package blog

import (
	"broka/internal/exchange"
	"broka/internal/platform"
	"encoding/xml"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const published = " a.published IS NOT NULL AND a.published<=now() "
const cards = "a.id,a.slug,a.title,a.summary,a.section,a.cover,a.asset,a.published,a.updated,a.featured,a.language,a.topic,a.replies,a.discussion,u.name"
const join = " FROM blog_articles a JOIN blog_people u ON u.id=a.uid "

func home(p *page) {
	q := p.URL.Query()
	keyword := strings.TrimSpace(q.Get("q"))
	section := q.Get("section")
	check(len(keyword) <= 400 && len(section) <= 200, 422)
	n := min(max(1, integer(q.Get("page"))), 100000)
	args := []any{keyword, section, (n - 1) * 10}
	rows := p.rows("SELECT "+cards+join+"WHERE"+published+`AND ($1::text='' OR position(lower($1) IN lower(a.title||' '||a.summary||' '||a.body))>0)
 AND ($2::text='' OR a.section=$2) ORDER BY a.featured DESC,a.published DESC,a.id DESC LIMIT 11 OFFSET $3`, args...)
	p.d["More"] = len(rows) > 10
	p.d["Articles"] = rows[:min(10, len(rows))]
	p.d["Page"] = n
	p.d["Sections"] = p.rows("SELECT DISTINCT section FROM blog_articles a WHERE" + published + "ORDER BY section LIMIT 60")
	p.d["Q"], p.d["Section"] = keyword, section
	p.d["Index"] = keyword == "" && section == "" && n == 1
	p.render("home", p.d["Site"].(string))
}
func article(p *page) {
	a := p.one("SELECT "+cards+",a.body,a.uid"+join+"WHERE"+published+"AND a.slug=$1", p.PathValue("slug"))
	p.d["Article"] = a
	p.d["Track"] = p.library().Track(p.Context(), a["uid"].(int64))
	p.d["Desc"] = a["summary"]
	p.d["Index"] = true
	if p.has("comments") {
		p.d["Comments"] = p.rows(p.library().Query("comments", "approved"), a["id"])
	}
	if p.library().Policy("related", "showRelated", map[string]string{"section": fmt.Sprint(a["section"])}, true) {
		p.d["Related"] = p.rows(p.library().Query("related", "articles"), a["id"], a["section"], p.library().Rule("related", "blog", 20))
	}
	p.d["Submitted"] = p.URL.Query().Has("sent")
	img := fmt.Sprintf("%s/static/cover%d.svg", p.Base, a["cover"])
	if a["asset"] != nil {
		img = fmt.Sprintf("%s/cover/%d/%d", p.Base, a["id"], a["asset"])
	}
	p.d["Image"] = img
	p.d["JSONLD"] = data{"image": img, "@context": "https://schema.org", "@type": "BlogPosting", "headline": a["title"], "description": a["summary"], "url": p.d["Canonical"], "datePublished": a["published"], "dateModified": a["updated"], "inLanguage": a["language"], "author": data{"@type": "Person", "name": a["name"]}}
	p.render("article", a["title"].(string))
}
func comment(p *page) {
	check(p.d["Config"].(data)["comments"] == true, 403)
	p.limit("comments", int64(p.library().Rule("comments", "submissions", 5)))
	var name string
	if p.user > 0 {
		name = p.d["Me"].(data)["name"].(string)
	} else {
		name = p.val("name", 2, 45)
	}
	check(p.exec("INSERT INTO blog_comments(article,name,body) SELECT id,$1,$2 FROM blog_articles a WHERE"+published+"AND slug=$3", name, p.val("comment", 2, p.library().Rule("comments", "length", 2000)), p.PathValue("slug")) == 1, 404)
	p.redirect("/p/" + url.PathEscape(p.PathValue("slug")) + "?sent=1#comments")
}
func editor(p *page) {
	check(p.user != 0, 401)
	check(p.d["Me"].(data)["reader"] != true, 403)
	if id := integer(p.URL.Query().Get("id")); id != 0 {
		a := p.one("SELECT * FROM blog_articles WHERE id=$1 AND (uid=$2 OR $3)", id, p.user, p.admin)
		p.d["History"] = p.rows("SELECT version,saved FROM blog_revisions WHERE article=$1 ORDER BY version DESC LIMIT 30", id)
		if rev := integer(p.URL.Query().Get("version")); rev != 0 {
			old := p.one("SELECT snapshot FROM blog_revisions WHERE article=$1 AND version=$2", id, rev)["snapshot"].(data)
			for _, k := range []string{"title", "body", "summary", "section", "language", "cover"} {
				a[k] = old[k]
			}
			a["cover"] = int(a["cover"].(float64))
			a["asset"] = nil
			if n, ok := old["asset"].(float64); ok {
				a["asset"] = int64(n)
			}
			p.d["Restoring"] = rev
		}
		if t, ok := a["published"].(time.Time); ok {
			a["schedule"] = p.l.ScheduleInput(t)
		} else {
			a["schedule"] = ""
		}
		p.d["Edit"] = a
	}
	p.render("edit", p.l.T("ویرایش نوشته", "Edit post"))
}
func preview(p *page) {
	check(p.user != 0, 401)
	check(p.d["Me"].(data)["reader"] != true, 403)
	p.w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(p.w, platform.Markdown(p.val("body", 0, 100000)))
}
func save(p *page) {
	check(p.user != 0, 401)
	check(p.d["Me"].(data)["reader"] != true, 403)
	id, rev := integer(p.PostFormValue("id")), integer(p.PostFormValue("revision"))
	title, slug, summary, body := p.val("title", 2, 180), p.val("slug", 1, 120), p.val("summary", 2, 420), p.val("body", 2, 100000)
	guard(p.library().Before("beforeArticle", map[string]string{"title": title, "body": body, "slug": slug, "publish": p.PostFormValue("publish")}))
	cover := integer(p.PostFormValue("cover"))
	lang := p.PostFormValue("language")
	check(exchange.Slug.MatchString(slug) && cover >= 1 && cover <= 4 && platform.Packs[lang].Code != "", 422)
	var pub any
	switch p.PostFormValue("publish") {
	case "now":
		pub = time.Now().UTC()
	case "later":
		clock := platform.Display{Zone: "UTC", Calendar: "gregory"}
		if p.PostForm.Has("scheduleZone") {
			check(p.PostFormValue("scheduleZone") == p.l.Zone && p.PostFormValue("scheduleCalendar") == p.l.Calendar, 409)
			clock = p.l
		}
		d, valid := clock.ParseSchedule(p.PostFormValue("schedule"))
		check(valid && d.After(time.Now()), 422)
		pub = d
	case "draft":
	default:
		check(false, 422)
	}
	featured, discussion := p.PostForm.Has("featured"), p.PostForm.Has("discussion")
	if !p.has("bridge") {
		discussion = false
	}
	args := []any{title, slug, summary, body, p.val("section", 1, 44), cover, lang, pub, featured, discussion}
	img, err := platform.Image(p.Context(), p.Request, "photo", false)
	check(err == nil, 422)
	ctx := p.Context()
	must(pgx.BeginFunc(ctx, p.DB, func(tx pgx.Tx) error {
		var e error
		if id == 0 {
			e = tx.QueryRow(ctx, `INSERT INTO blog_articles(title,slug,summary,body,section,cover,language,published,featured,discussion,uid,next_sync)
   VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,CASE WHEN $10 THEN $8::timestamptz END) RETURNING id`, append(args, p.user)...).Scan(&id)
		} else {
			x, err := tx.Exec(ctx, `INSERT INTO blog_revisions(article,version,snapshot)
    SELECT id,revision,jsonb_build_object('title',title,'summary',summary,'body',body,'section',section,'cover',cover,'language',language,'asset',asset) FROM blog_articles
    WHERE id=$1 AND revision=$2 AND (uid=$3 OR $4) FOR UPDATE`, id, rev, p.user, p.admin)
			if err != nil {
				return err
			}
			check(x.RowsAffected() == 1, 409)
			if !p.has("bridge") {
				var existing bool
				if err := tx.QueryRow(ctx, "SELECT discussion FROM blog_articles WHERE id=$1", id).Scan(&existing); err != nil {
					return err
				}
				args[9] = existing
			}
			_, e = tx.Exec(ctx, `UPDATE blog_articles SET title=$1,slug=$2,summary=$3,body=$4,section=$5,cover=$6,language=$7,
    published=CASE WHEN $13 AND published<=now() THEN published ELSE $8 END,featured=$9,discussion=$10,revision=revision+1,updated=now(),tries=0,last_error='',
    next_sync=CASE WHEN $10 OR discussion OR topic IS NOT NULL THEN now() END,
    topic=CASE WHEN $10 AND $8::timestamptz<=now() THEN topic END WHERE id=$11 AND revision=$12`, append(args, id, rev, p.PostFormValue("publish") == "now")...)
		}
		if e != nil {
			return e
		}
		switch {
		case img != nil:
			_, e = tx.Exec(ctx, `WITH saved AS (INSERT INTO blog_covers(article,version,body) SELECT id,revision,$2 FROM blog_articles WHERE id=$1 RETURNING version) UPDATE blog_articles SET asset=(SELECT version FROM saved) WHERE id=$1`, id, img)
		case p.PostForm.Has("clearCover"):
			_, e = tx.Exec(ctx, "UPDATE blog_articles SET asset=NULL WHERE id=$1", id)
		case integer(p.PostFormValue("restore")) > 0:
			x, err := tx.Exec(ctx, `UPDATE blog_articles SET asset=(snapshot->>'asset')::bigint FROM blog_revisions WHERE id=$1 AND article=id AND version=$2`, id, integer(p.PostFormValue("restore")))
			if err != nil {
				return err
			}
			check(x.RowsAffected() == 1, 409)
		}
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, "INSERT INTO blog_audit(uid,action,target) VALUES($1,$2,$3)", p.user, p.PostFormValue("publish"), id)
		return e
	}))
	p.redirect("/studio")
}
func studio(p *page) {
	if p.user == 0 {
		if v := p.URL.Query().Get("continue"); v != "" {
			if _, e := p.federation().ReadRequest(v); e == nil {
				p.d["Continue"] = v
			}
		}
		if p.d["SSO"] == true {
			p.render("login", p.l.T("ورود به بلاگ", "Sign in to Blog"))
		} else {
			p.render("login", p.l.T("ورود به تحریریه", "Editorial sign in"))
		}
		return
	}
	if p.d["Me"].(data)["reader"] == true {
		p.render("reader", p.l.T("حساب خواننده", "Reader account"))
		return
	}
	n := max(1, min(integer(p.URL.Query().Get("page")), 100000))
	list := p.rows("SELECT "+cards+",a.revision,a.synced,a.last_error,a.next_sync,a.published>now() AS scheduled"+join+"WHERE $1 OR a.uid=$2 ORDER BY a.updated DESC LIMIT 31 OFFSET $3", p.admin, p.user, (n-1)*30)
	p.d["Articles"] = list[:min(30, len(list))]
	p.d["More"] = len(list) > 30
	p.d["Page"] = n
	if p.admin {
		p.identityPanel()
		p.d["Writers"] = p.rows("SELECT id,name,admin,disabled FROM blog_people WHERE NOT reader ORDER BY id")
		if p.has("comments") {
			p.d["Queue"] = p.rows(p.library().Query("comments", "moderation"), p.library().Rule("comments", "queue", 100))
		}
		p.d["Audit"] = p.rows("SELECT b.action,b.target,u.name,b.created FROM blog_audit b JOIN blog_people u ON u.id=b.uid ORDER BY b.id DESC LIMIT 30")
	}
	p.render("studio", p.l.T("تحریریه", "Editorial desk"))
}
func manage(p *page) {
	check(p.admin, 403)
	act := p.PostFormValue("action")
	id := integer(p.PostFormValue("id"))
	switch act {
	case "logo":
		if p.PostForm.Has("clear") {
			p.exec("DELETE FROM blog_logo")
			break
		}
		img, e := platform.Image(p.Context(), p.Request, "logo", true)
		check(e == nil && img != nil, 422)
		p.exec("INSERT INTO blog_logo(body) VALUES($1) ON CONFLICT(singleton) DO UPDATE SET body=excluded.body", img)
	case "favicon":
		if p.PostForm.Has("clear") {
			p.exec("DELETE FROM blog_favicon")
			break
		}
		img, e := platform.Image(p.Context(), p.Request, "favicon", true)
		check(e == nil && img != nil, 422)
		p.exec("INSERT INTO blog_favicon(body) VALUES($1) ON CONFLICT(singleton) DO UPDATE SET body=excluded.body", img)
	case "config":
		d := platform.Form(p.Request)
		check(d.Valid(), 422)
		sync := p.PostForm.Has("sync")
		comments := p.PostForm.Has("comments")
		cfg := p.d["Config"].(data)
		if !p.has("comments") {
			comments = cfg["comments"].(bool)
		}
		if !p.has("bridge") {
			sync = cfg["sync"].(bool)
		}
		check(!sync || p.Key != "", 422)
		p.exec("UPDATE blog_settings SET fa=$1,en=$2,intro_fa=$3,intro_en=$4,comments=$5,sync=$6,display=$7", p.val("fa", 1, 42), p.val("en", 1, 42), p.val("intro_fa", 1, 200), p.val("intro_en", 1, 200), comments, sync, d.JSON())
	case "writer":
		name, email, pass := p.val("name", 2, 40), strings.ToLower(p.val("email", 3, 254)), p.PostFormValue("password")
		check(platform.ValidAccount(name, email) && platform.ValidPassword(pass), 422)
		id = p.one("INSERT INTO blog_people(name,email,pass) VALUES($1,$2,$3) RETURNING id", name, email, platform.Hash(pass))["id"].(int64)
	case "toggle":
		check(p.exec("UPDATE blog_people SET disabled=NOT disabled WHERE id=$1 AND NOT admin", id) == 1, 403)
		p.exec("DELETE FROM blog_sessions WHERE uid=$1", id)
	case "moderate":
		p.exec("UPDATE blog_comments SET approved=NOT approved WHERE id=$1", id)
	case "remove":
		p.exec("DELETE FROM blog_comments WHERE id=$1", id)
	case "retry":
		p.exec("UPDATE blog_articles SET next_sync=now(),tries=0 WHERE id=$1 AND (discussion OR topic IS NOT NULL OR last_error<>'')", id)
	default:
		check(false, 422)
	}
	p.exec("INSERT INTO blog_audit(uid,action,target) VALUES($1,$2,$3)", p.user, act, id)
	p.redirect("/studio")
}
func robots(p *page) {
	p.w.Header().Set("Content-Type", "text/plain")
	fmt.Fprintf(p.w, "User-agent: *\nDisallow: %s/studio\nSitemap: %s/sitemap.xml\n", p.prefix, p.Base)
}
func feed(p *page) {
	type item struct {
		Title     string `xml:"title"`
		Link      string `xml:"link"`
		Summary   string `xml:"description"`
		Published string `xml:"pubDate"`
	}
	type channel struct {
		Title string `xml:"title"`
		Link  string `xml:"link"`
		Desc  string `xml:"description"`
		Items []item `xml:"item"`
	}
	ch := channel{p.d["Site"].(string), p.Base + "/", p.d["Desc"].(string), nil}
	for _, v := range p.rows("SELECT slug,title,summary,published FROM blog_articles a WHERE"+published+" ORDER BY published DESC LIMIT $1", p.library().Rule("syndication", "limit", 100)) {
		ch.Items = append(ch.Items, item{v["title"].(string), p.Base + "/p/" + url.PathEscape(v["slug"].(string)), v["summary"].(string), v["published"].(time.Time).Format(time.RFC1123Z)})
	}
	p.w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	fmt.Fprint(p.w, xml.Header, `<rss version="2.0">`)
	must(xml.NewEncoder(p.w).Encode(ch))
	fmt.Fprint(p.w, "</rss>")
}
func sitemap(p *page) {
	const batch int64 = 20000
	part := integer(p.URL.Query().Get("part"))
	check(part <= 100000000, 404)
	var high int64
	if part == 0 {
		high = p.one("SELECT coalesce(max(id),0) AS n FROM blog_articles a WHERE" + published)["n"].(int64)
	}
	p.w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	if part == 0 && high > batch {
		fmt.Fprint(p.w, xml.Header, `<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
		for i := int64(1); (i-1)*batch < high; i++ {
			fmt.Fprint(p.w, "<sitemap><loc>")
			must(xml.EscapeText(p.w, []byte(fmt.Sprintf("%s/sitemap.xml?part=%d", p.Base, i))))
			fmt.Fprint(p.w, "</loc></sitemap>")
		}
		fmt.Fprint(p.w, "</sitemapindex>")
		return
	}
	part = max(part, 1)
	rows, err := p.DB.Query(p.Context(), "SELECT slug,updated FROM blog_articles a WHERE"+published+" AND id BETWEEN $1 AND $2 ORDER BY id", (part-1)*batch+1, part*batch)
	must(err)
	defer rows.Close()
	fmt.Fprint(p.w, xml.Header, `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	if part == 1 {
		fmt.Fprint(p.w, "<url><loc>")
		must(xml.EscapeText(p.w, []byte(p.Base+"/")))
		fmt.Fprint(p.w, "</loc></url>")
	}
	for rows.Next() {
		var slug string
		var updated time.Time
		must(rows.Scan(&slug, &updated))
		fmt.Fprint(p.w, "<url><loc>")
		must(xml.EscapeText(p.w, []byte(p.Base+"/p/"+url.PathEscape(slug))))
		fmt.Fprintf(p.w, "</loc><lastmod>%s</lastmod></url>", updated.UTC().Format(time.RFC3339))
	}
	must(rows.Err())
	fmt.Fprint(p.w, "</urlset>")
}
func brand(p *page) {
	q := "SELECT body FROM blog_logo"
	if p.URL.Path == "/favicon.png" {
		q = "SELECT body FROM blog_favicon"
	}
	logo := p.one(q)
	p.w.Header().Set("Content-Type", "image/png")
	p.w.Write(logo["body"].([]byte))
}
func cover(p *page) {
	row := p.one(`SELECT c.body,c.object_key FROM blog_covers c JOIN blog_articles a ON c.article=a.id WHERE c.article=$1 AND c.version=$2 AND ($3 OR (a.uid=$4 AND EXISTS(SELECT FROM blog_people WHERE id=$4 AND NOT reader)) OR (a.asset=c.version AND `+published+`))`, integer(p.PathValue("id")), integer(p.PathValue("version")), p.admin, p.user)
	if row["body"] == nil {
		guard(p.library().CloudImage(p.w, p.Request, row))
		return
	}
	p.w.Header().Set("Content-Type", "image/jpeg")
	p.w.Write(row["body"].([]byte))
}
