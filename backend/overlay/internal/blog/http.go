package blog

import (
	"broka/internal/library"
	"broka/internal/platform"
	"broka/web"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type data = map[string]any
type page struct {
	tpl *template.Template
	*App
	*http.Request
	w     http.ResponseWriter
	d     data
	user  int64
	admin bool
	l     platform.Display
}

func rnd() string {
	var b [32]byte
	_, e := rand.Read(b[:])
	must(e)
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func hash(v string) []byte { b := sha256.Sum256([]byte(v)); return b[:] }
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func check(ok bool, code int) {
	if !ok {
		panic(code)
	}
}
func integer(v string) int64 { n, _ := strconv.ParseInt(v, 10, 64); return max(0, n) }
func (p *page) val(key string, min, max int) string {
	v := strings.TrimSpace(p.PostFormValue(key))
	n := utf8.RuneCountInString(v)
	check(n >= min && n <= max && utf8.ValidString(v) && !strings.ContainsRune(v, 0), 422)
	return v
}
func (p *page) rows(sql string, v ...any) []data {
	r, e := p.DB.Query(p.Context(), sql, v...)
	must(e)
	x, e := pgx.CollectRows(r, pgx.RowToMap)
	must(e)
	return x
}
func (p *page) one(q string, v ...any) data {
	rows := p.rows(q, v...)
	check(len(rows) > 0, 404)
	return rows[0]
}
func (p *page) exec(q string, v ...any) int64 {
	x, e := p.DB.Exec(p.Context(), q, v...)
	must(e)
	return x.RowsAffected()
}
func (p *page) cookie(name string) string {
	c, e := p.Cookie("bb_" + name)
	if e != nil {
		return ""
	}
	return c.Value
}
func (p *page) set(name, v string, age int) {
	http.SetCookie(p.w, &http.Cookie{Name: "bb_" + name, Value: v, Path: p.prefix + "/", HttpOnly: true, Secure: strings.HasPrefix(p.Base, "https://"), SameSite: http.SameSiteLaxMode, MaxAge: age})
}
func (p *page) redirect(path string) { http.Redirect(p.w, p.Request, p.prefix+path, 303) }
func (p *page) limit(k string, n int64) {
	addr, _, _ := net.SplitHostPort(p.RemoteAddr)
	if p.user != 0 {
		addr = "user:" + strconv.FormatInt(p.user, 10)
	}
	count := p.one(`INSERT INTO blog_limits(id,n,until_at) VALUES($1,1,now()+interval '1 minute') ON CONFLICT(id) DO UPDATE SET
 n=CASE WHEN blog_limits.until_at<now() THEN 1 ELSE blog_limits.n+1 END,until_at=CASE WHEN blog_limits.until_at<now() THEN excluded.until_at ELSE blog_limits.until_at END RETURNING n`, k+addr)
	check(int64(count["n"].(int32)) <= n, 429)
}
func (p *page) render(view, title string) {
	p.d["Title"] = title
	p.d["View"] = view
	p.d["Widgets"] = p.library().Widgets(p.Context(), view, p.l.Code)
	var b bytes.Buffer
	must(p.tpl.ExecuteTemplate(&b, "blog", p.d))
	p.w.Header().Set("Content-Type", "text/html; charset=utf-8")
	p.w.Header().Set("Content-Language", p.l.Code)
	b.WriteTo(p.w)
}
func (p *page) recover() {
	e := recover()
	if e == nil {
		return
	}
	status, ok := e.(int)
	if !ok {
		status = 500
		if err, ok := e.(error); ok {
			var pg *pgconn.PgError
			if errors.Is(err, context.Canceled) && errors.Is(p.Context().Err(), context.Canceled) {
				return
			}
			if errors.Is(err, context.DeadlineExceeded) {
				status = 503
			} else if errors.As(err, &pg) && pg.Code == "23505" {
				status = 409
			}
		}
		if status == 500 {
			slog.Error("blog route failed", "route", p.Pattern, "error", fmt.Sprint(e))
		}
	}
	msg := map[int]string{401: p.l.T("ایمیل یا رمز نادرست است.", "Sign in with valid credentials."), 403: p.l.T("دسترسی ندارید.", "Permission denied."), 404: p.l.T("یافت نشد.", "Page not found."), 409: p.l.T("نسخه یا شناسه تکراری است. صفحه را تازه کنید.", "Conflicting revision or duplicate name. Reload first."), 422: p.l.T("ورودی معتبر نیست.", "Check your input."), 429: p.l.T("یک دقیقه صبر کنید.", "Please wait a minute."), 503: p.l.T("فروم در دسترس نیست. ورود محلی فعال است.", "Forum is unavailable. Local sign-in still works."), 500: p.l.T("خطای سرویس", "Service error")}[status]
	http.Error(p.w, msg, status)
}
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /sso/exchange", a.federation())
	assets, _ := fs.Sub(web.FS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(assets)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if a.DB.Ping(ctx) != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	for pattern, fn := range map[string]func(*page){
		"GET /x/{addon}": extensionPage, "POST /x/{addon}": extensionPage,
		"GET /x/{addon}/{path...}": extensionPage, "POST /x/{addon}/{path...}": extensionPage,
		"GET /sound": mediaDesk, "POST /sound": mediaDesk, "GET /play/{id}": mediaPlay, "GET /extension/{addon}/{file}": extensionFile, "GET /extension/{file}": extensionFile, "POST /extensions": extensions, "GET /extensions": extensions,
		"GET /privacy": privacy, "POST /privacy": privacy,
		"GET /{$}": home, "GET /p/{slug}": article, "POST /p/{slug}": comment,
		"GET /feed.xml": feed, "GET /sitemap.xml": sitemap, "GET /robots.txt": robots,
		"GET /sso/authorize": blogSSO, "POST /sso/authorize": blogSSO, "POST /sso/start": blogSSO, "GET /sso/callback": blogSSO,
		"POST /sso/admin": blogIdentityAdmin, "POST /sso/account": blogIdentityAccount,
		"GET /studio": studio, "GET /brand.png": brand, "GET /favicon.png": brand, "GET /cover/{id}/{version}": cover, "POST /studio": manage, "POST /login": login, "POST /password": password, "POST /logout": logout,
		"GET /edit": editor, "POST /edit": save, "POST /preview": preview, "GET /display": display, "POST /display": display,
	} {
		mux.HandleFunc(pattern, a.wrap(fn))
	}
	gate := make(chan struct{}, 128)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case gate <- struct{}{}:
			defer func() { <-gate }()
		default:
			http.Error(w, "busy", 503)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		destinations := "'self'"
		// Chromium applies form-action to the 303 redirect from the sign-in form.
		if path := r.URL.Path; path == "/studio" || path == "/login" || strings.HasPrefix(path, "/sso/") {
			if origin := a.federation().Origin(); origin != "" {
				destinations += " " + origin + "/sso/"
			}
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; "+library.Policy()+"img-src 'self' data: "+library.ImageOrigin()+"; style-src 'self'; script-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action "+destinations+"; object-src 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if strings.HasPrefix(a.Base, "https://") {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		mux.ServeHTTP(w, r)
	})
	if a.prefix != "" {
		return http.StripPrefix(a.prefix, handler)
	}
	return handler
}
func (a *App) wrap(h func(*page)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		deadline := 12 * time.Second
		if r.URL.Path == "/sound" || r.URL.Path == "/extensions" {
			deadline = 45 * time.Second
		}
		ctx, cancel := context.WithTimeout(r.Context(), deadline)
		defer cancel()
		d := data{"Base": a.Base, "P": a.prefix, "Forum": a.Forum, "SyncReady": a.Key != "", "Canonical": a.Base + r.URL.EscapedPath()}
		p := &page{App: a, w: w, Request: r.WithContext(ctx), d: d}
		defer p.recover()
		cfg := p.one("SELECT *,EXISTS(SELECT FROM blog_logo) AS logo,EXISTS(SELECT FROM blog_favicon) AS favicon FROM blog_settings")
		site := platform.Parse(cfg["display"].(string))
		pref := platform.FromCookie(p.cookie("display"))
		if tok := p.cookie("session"); tok != "" {
			found := p.rows("SELECT u.id,u.name,u.admin,u.display,u.reader,u.sso_managed,u.sso_sync,u.sso_grant,u.sso_peer,u.sso_sub,u.sso_name,u.sso_contact,u.sso_status,u.sso_synced,s.sso_from::text AS sso_from,s.sso_checked>now()-interval '45 seconds' AS fresh FROM blog_people u JOIN blog_sessions s ON u.id=s.uid WHERE NOT u.disabled AND s.expires>now() AND s.token=$1", hash(tok))
			if len(found) > 0 && a.federation().Validate(ctx, cfg, found[0], tok) {
				u := found[0]
				p.user = u["id"].(int64)
				p.admin = u["admin"].(bool)
				pref = platform.Parse(u["display"].(string))
				d["Me"] = u
			}
		}
		if lang := p.URL.Query().Get("lang"); p.Method == "GET" && platform.Packs[lang].Code != "" {
			pref.Code = lang
		}
		p.l = platform.Resolve(site, pref)
		d["Config"] = cfg
		p.tpl = p.library().Load(ctx, d)
		p.l.Configure(cfg)
		d["Custom"] = pref
		csrf := p.cookie("csrf")
		if len(csrf) != 43 {
			csrf = rnd()
			p.set("csrf", csrf, 86400*30)
		}
		if p.Method == "POST" {
			base, _ := url.Parse(a.Base)
			origin := r.Header.Get("Origin")
			check((origin == "" || origin == base.Scheme+"://"+base.Host) && r.Header.Get("Sec-Fetch-Site") != "cross-site", 403)
			if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				check(p.user != 0, 401)
				select {
				case a.uploads <- struct{}{}:
					defer func() { <-a.uploads }()
				default:
					check(false, 429)
				}
				limit := int64(4 << 20)
				if p.URL.Path == "/sound" {
					limit = (int64(cfg["media_mb"].(int32)) + 1) << 20
				}
				p.Body = http.MaxBytesReader(w, p.Body, limit)
				check(p.ParseMultipartForm(limit) == nil, 422)
				defer p.MultipartForm.RemoveAll()
			} else {
				p.Body = http.MaxBytesReader(w, p.Body, 1<<20)
				check(p.ParseForm() == nil, 422)
			}
			check(subtle.ConstantTimeCompare([]byte(csrf), []byte(p.PostForm.Get("csrf"))) == 1, 403)
		}
		d["CSRF"], d["UID"], d["Admin"], d["Config"], d["L"], d["Defaults"] = csrf, p.user, p.admin, cfg, p.l, platform.Resolve(site, platform.Display{})
		n := a.federation()
		d["SSOReady"], d["SSO"], d["Peer"], d["BlogSide"] = n.Ready(), n.Enabled(cfg), n.Peer, true
		d["LocalOnly"] = p.URL.Query().Get("logout") == "local"
		if p.user > 0 {
			d["HasIdentity"] = d["Me"].(data)["sso_grant"] != ""
		}
		d["Site"] = p.l.T(cfg["fa"].(string), cfg["en"].(string))
		d["Desc"] = p.l.T(cfg["intro_fa"].(string), cfg["intro_en"].(string))
		p.checkPackage()
		h(p)
	}
}
func display(p *page) {
	if p.Method == "GET" {
		p.render("display", p.l.T("زبان و نمایش", "Language and display"))
		return
	}
	d := platform.Form(p.Request)
	if p.PostForm.Has("reset") {
		d = platform.Display{}
	}
	check(d.Valid(), 422)
	if p.user > 0 {
		p.exec("UPDATE blog_people SET display=$1,sso_contact='',sso_name='',sso_status=CASE WHEN sso_grant<>'' THEN 'local' ELSE sso_status END,sso_sync=CASE WHEN sso_sub IS NULL THEN sso_sync ELSE false END WHERE id=$2", d.JSON(), p.user)
	}
	p.set("display", d.Cookie(), 31536000)
	p.redirect("/")
}
func login(p *page) {
	p.limit("login", 10)
	people := p.rows("SELECT pass,id FROM blog_people WHERE email=lower($1) AND NOT disabled", p.val("email", 3, 254))
	pass := ""
	if len(people) != 0 {
		pass = people[0]["pass"].(string)
	}
	check(platform.Verify(p.PostFormValue("password"), pass) && len(people) == 1, 401)
	tok := rnd()
	p.exec("DELETE FROM blog_sessions WHERE expires<now() OR token=$1", hash(p.cookie("session")))
	p.exec("DELETE FROM blog_limits WHERE until_at<now()")
	check(p.exec("INSERT INTO blog_sessions(token,uid,expires) SELECT $1,id,now()+interval '12 hours' FROM blog_people WHERE id=$2 AND NOT disabled AND pass=$3 FOR SHARE", hash(tok), people[0]["id"], pass) == 1, 403)
	p.set("session", tok, 43200)
	p.set("csrf", rnd(), 86400)
	if v := p.PostFormValue("continue"); v != "" {
		if _, e := p.federation().ReadRequest(v); e == nil {
			p.redirect("/sso/authorize?request=" + url.QueryEscape(v))
			return
		}
	}
	p.redirect("/studio")
}
func logout(p *page) {
	ok := !p.PostForm.Has("both") || p.federation().EndBoth(p.Context(), p.cookie("session"))
	p.exec("DELETE FROM blog_sessions WHERE token=$1", hash(p.cookie("session")))
	p.set("session", "", -1)
	p.set("csrf", rnd(), 86400)
	if !ok {
		p.redirect("/studio?logout=local")
		return
	}
	p.redirect("/")
}

// Rotate credentials and revoke every browser session atomically.
func password(p *page) {
	check(p.user != 0, 401)
	check(p.d["Me"].(data)["sso_managed"] != true, 403)
	p.limit("password", 5)
	current, next := p.PostFormValue("current"), p.PostFormValue("next")
	check(platform.ValidPassword(next) && next != current && next == p.PostFormValue("repeat"), 422)
	encoded := p.one("SELECT pass FROM blog_people WHERE id=$1 AND NOT disabled", p.user)["pass"].(string)
	check(platform.Verify(current, encoded), 401)
	updated := platform.Hash(next)
	ctx := p.Context()
	must(pgx.BeginFunc(ctx, p.DB, func(tx pgx.Tx) error {
		row, e := tx.Exec(ctx, "UPDATE blog_people SET pass=$1 WHERE id=$2 AND pass=$3 AND NOT disabled", updated, p.user, encoded)
		if e != nil {
			return e
		}
		check(row.RowsAffected() == 1, 409)
		if _, e = tx.Exec(ctx, "DELETE FROM blog_sessions WHERE uid=$1", p.user); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, "INSERT INTO blog_audit(uid,action,target) VALUES($1,'password',$1)", p.user)
		return e
	}))
	p.set("session", "", -1)
	p.set("csrf", rnd(), 86400)
	p.redirect("/studio")
}
