package forum

import (
	"broka/internal/library"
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

	"broka/internal/platform"
	"broka/internal/store"
	"broka/web"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type M = map[string]any
type App struct {
	packages       library.Engine
	PushPublic     string
	Billing        Billing
	MFAKey         []byte
	publicSummary  summary
	replies        replyQueues
	Mailer         Mailer
	DB             *pgxpool.Pool
	Base, BotToken string
	BotID          int64
	chatHub        chatHub
	tpl            *template.Template
}
type request struct {
	tpl             *template.Template
	loc             platform.Display
	scope           []int64
	openIDs, public map[int64]bool
	*App
	context.Context
	*http.Request
	w              http.ResponseWriter
	db             store.DB
	data           M
	uid            int64
	level          int
	admin, en, bot bool
	csrf           string
}
type problem struct {
	code   int
	fa, en string
}

func fail(n int, fa, en string) { panic(problem{n, fa, en}) }
func check(err error) {
	if err != nil {
		panic(err)
	}
}
func missing() { fail(404, "این صفحه پیدا نشد.", "Page not found.") }
func denied()  { fail(403, "اجازهٔ این کار را ندارید.", "Permission denied.") }
func invalid() {
	fail(422, "لطفاً اطلاعات فرم را بررسی کنید.", "Check your input and try again.")
}
func (r *request) rows(q string, args ...any) []M {
	rows, err := r.db.Query(r.Context, q, args...)
	check(err)
	v, err := pgx.CollectRows(rows, pgx.RowToMap)
	check(err)
	return v
}
func (r *request) one(q string, args ...any) M {
	rows := r.rows(q, args...)
	if len(rows) == 0 {
		missing()
	}
	return rows[0]
}
func (r *request) exec(q string, args ...any) int64 {
	tag, err := r.db.Exec(r.Context, q, args...)
	check(err)
	return tag.RowsAffected()
}
func (r *request) id(q string, args ...any) int64 {
	var id int64
	check(r.db.QueryRow(r.Context, q, args...).Scan(&id))
	return id
}
func (r *request) tx(f func()) {
	tx, err := r.DB.Begin(r.Context)
	check(err)
	defer func() { r.db = r.DB; tx.Rollback(context.Background()) }()
	r.db = tx
	f()
	check(tx.Commit(r.Context))
}
func num(s string) int64 {
	v, e := strconv.ParseInt(s, 10, 64)
	if e != nil || v < 1 {
		return 0
	}
	return v
}
func (r *request) pathID() int64 {
	n := num(r.PathValue("id"))
	if n == 0 {
		missing()
	}
	return n
}
func (r *request) val(k string, min, max int) string {
	s := strings.TrimSpace(r.PostFormValue(k))
	n := utf8.RuneCountInString(s)
	if n < min || n > max || !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		invalid()
	}
	return s
}
func random() string {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	check(err)
	return base64.RawURLEncoding.EncodeToString(b)
}
func digest(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }
func equal(a, b string) bool {
	return len(a) > 0 && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
func (r *request) cookie(k string) string {
	c, e := r.Cookie(r.cookiePrefix() + k)
	if e != nil {
		return ""
	}
	return c.Value
}
func (r *request) set(k, v string, age int) {
	http.SetCookie(r.w, &http.Cookie{Name: r.cookiePrefix() + k, Value: v, MaxAge: age, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(r.Base, "https://")})
}
func (r *request) redirect(s string) { http.Redirect(r.w, r.Request, s, http.StatusSeeOther) }
func local(s string) string {
	if !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") || strings.ContainsAny(s, "\\\r\n") {
		return "/"
	}
	return s
}
func (r *request) back() { r.redirect(local(r.PostFormValue("back"))) }
func (r *request) tr(fa, en string) string {
	if r.loc.Code != "" {
		return r.loc.T(fa, en)
	}
	if r.en {
		return en
	}
	return fa
}
func (r *request) require() {
	if r.uid == 0 {
		fail(401, "برای ادامه وارد حساب خود شوید.", "Please sign in to continue.")
	}
}
func (r *request) adminOnly() {
	if !r.admin {
		denied()
	}
}
func (r *request) staff() {
	if r.level < 2 {
		denied()
	}
}
func (r *request) writable() {
	r.require()
	if r.level == 1 {
		me := r.data["Me"].(M)
		if me["muted"] == true {
			fail(403, "ارسال برای حساب شما موقتاً بسته است.", "Posting temporarily restricted.")
		}
		if r.data["Config"].(M)["require_email"] == true && me["verified"] != true {
			fail(403, "ابتدا از صفحهٔ امنیت ایمیلتان را تأیید کنید.", "Verify your email on the security page.")
		}
	}
	if r.level < 2 && r.data["Config"].(M)["readonly"].(bool) {
		fail(403, "ارسال موقتاً بسته است.", "Posting is paused.")
	}
}
func (r *request) audit(action string, target int64) {
	r.exec("INSERT INTO audit(uid,action,target) VALUES($1,$2,$3)", r.uid, action, target)
}
func (r *request) limit(scope string, max int) {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if r.uid != 0 {
		host = fmt.Sprint(r.uid)
	}
	r.throttle(scope+":"+host, max)
}
func (r *request) throttle(key string, max int) {
	count := r.id(`INSERT INTO limits(id,n,expires) VALUES($1,1,now()+interval '1 minute') ON CONFLICT(id) DO UPDATE SET
 n=CASE WHEN limits.expires<now() THEN 1 ELSE limits.n+1 END,expires=CASE WHEN limits.expires<now() THEN excluded.expires ELSE limits.expires END RETURNING n`, key)
	if count > int64(max) {
		r.w.Header().Set("Retry-After", "60")
		fail(429, "درخواست زیاد است. یک دقیقه صبر کنید.", "Too many requests. Wait a minute.")
	}
}

type endpoint func(*request)

func (a *App) Handler() http.Handler {
	a.tpl = PackageTemplates()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		b, _ := web.FS.ReadFile("static/sw.js")
		w.Write(b)
	})
	mux.HandleFunc("POST /billing/stripe", a.withPackage("memberships", a.stripe))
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
	for pattern, h := range map[string]endpoint{
		"GET /admin/ai": serviceAdmin, "POST /admin/ai": serviceAdmin, "GET /admin/recognition": recognition, "POST /admin/recognition": recognition,
		"GET /ai": aiStudio, "GET /ai/context": aiContext, "POST /ai": aiSettings, "POST /ai/run": aiRun, "GET /ai/font/{id}": aiFont,
		"GET /ref/{source}/{kind}/{id}": resolveRef, "GET /desk": desk, "POST /desk": desk, "GET /support": support, "POST /support": support, "GET /complete": complete, "POST /complete": complete,
		"GET /social": timeline, "POST /social": share, "GET /asset/{id}": asset, "GET /files": files, "POST /files": files,
		"GET /anonymous": anonymous, "POST /anonymous": anonymous,

		"GET /arena": arena, "POST /arena": arena, "GET /x/{addon}": extensionPage, "POST /x/{addon}": extensionPage,
		"GET /x/{addon}/{path...}": extensionPage, "POST /x/{addon}/{path...}": extensionPage,
		"GET /sound": mediaDesk, "POST /sound": mediaDesk, "GET /play/{id}": mediaPlay, "GET /extension/{addon}/{file}": extensionFile, "GET /extension/{file}": extensionFile, "POST /extensions": extensions, "GET /extensions": extensions,
		"GET /privacy": privacy, "POST /privacy": privacy,
		"GET /{$}": feed, "GET /categories": categories, "GET /members": members, "GET /u/{id}": profile, "GET /new": compose, "GET /t/{id}": thread, "GET /image/{id}": picture,
		"GET /recover": recoverPage, "POST /forgot": forgot, "POST /recover": resetPassword,
		"GET /login": authPage, "GET /register": authPage, "POST /login": login, "POST /register": register, "POST /logout": logout,
		"GET /chat": chat, "POST /chat": chat,
		"GET /messages/client.js": conversationClient,
		"GET /messages/account":   conversationKeys, "POST /messages/account": conversationKeys,
		"POST /messages/members": conversationMembers, "GET /messages/poll": conversationPoll,
		"POST /messages/read": readMail,
		"GET /display":        display, "POST /display": display, "GET /account": account, "POST /account": updateProfile, "POST /password": password, "POST /language": language,
		"POST /topics": create, "POST /t/{id}/reply": reply, "POST /t/{id}/action": topicAction, "POST /p/{id}": postAction, "GET /p/{id}/history": history,
		"GET /notifications": notifications, "POST /read": read, "GET /messages": messages, "POST /messages": sendMail,
		"GET /security": securityPage, "POST /security": securityAction, "GET /verify": verifyEmail, "POST /verify": verifyEmail,
		"GET /challenge": challenge, "POST /challenge": challenge,
		"POST /collections": collection, "GET /activity": discover, "POST /preferences": preferences, "POST /relation/{id}": relation, "POST /subscribe/{id}": watchCategory, "GET /rooms": roomList, "POST /rooms": rooms,
		"GET /upgrades": upgrades, "POST /checkout": checkout, "POST /device": device, "GET /avatar/{id}": portrait, "GET /brand.png": logo, "GET /favicon.png": logo, "GET /gallery": gallery, "GET /media/{id}": media, "GET /library": resourceLibrary, "GET /download/{id}": download, "POST /resources/{id}": resourceAction, "GET /admin/style": exportStyle, "GET /admin": admin, "POST /admin": manage,
		"GET /sitemap.xml": sitemap, "GET /robots.txt": robots, "GET /feed.xml": rss, "GET /legacy/{source}/{id}": legacy,
		"GET /api/v1/topics": apiTopics, "GET /api/v1/topics/{id}": apiThread, "POST /api/v1/topics": botPost, "POST /api/v1/topics/{id}/replies": botPost,
		"POST /preview": preview, "GET /p/{id}": permalink,
	} {
		mux.Handle(pattern, a.wrap(h))
	}
	// Bound parallel dynamic and multipart work independently per replica.
	active, uploads := make(chan struct{}, 256), make(chan struct{}, 16)
	large := make(chan struct{}, 3)
	streams := make(chan struct{}, 256)
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if !strings.HasPrefix(q.URL.Path, "/static/") && q.URL.Path != "/healthz" {
			gates := []chan struct{}{active}
			if q.Method == "GET" && q.URL.Path == "/chat" && q.URL.Query().Has("events") {
				gates = []chan struct{}{streams}
			}
			if q.Method == "POST" && strings.HasPrefix(q.Header.Get("Content-Type"), "multipart/") {
				gates = append(gates, uploads)
				if q.URL.Path == "/sound" {
					gates = append(gates, large)
				}
			}
			for _, gate := range gates {
				select {
				case gate <- struct{}{}:
					defer func() { <-gate }()
				default:
					w.Header().Set("Retry-After", "2")
					http.Error(w, "Server busy", 503)
					return
				}
			}
		}
		destinations := "'self'"
		w.Header().Set("Content-Security-Policy", "default-src 'self'; "+library.Policy()+"style-src 'self'; script-src 'self'; img-src 'self' data: "+library.ImageOrigin()+"; object-src 'none'; base-uri 'none'; form-action "+destinations+"; frame-ancestors 'none'")
		if strings.HasPrefix(a.Base, "https://") {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		w.Header().Set("Permissions-Policy", "camera=(self), microphone=(self), geolocation=()")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if strings.HasPrefix(q.URL.Path, "/static/") {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		} else {
			w.Header().Set("Cache-Control", "private, no-store")
		}
		mux.ServeHTTP(w, q)
	})
}
func (a *App) wrap(h endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		deadline := 12 * time.Second
		if q.URL.Path == "/admin/ai" || q.URL.Path == "/ai/run" || q.URL.Path == "/sound" || q.URL.Path == "/files" || q.URL.Path == "/social" || q.URL.Path == "/extensions" {
			deadline = 45 * time.Second
		}
		ctx, cancel := context.WithTimeout(q.Context(), deadline)
		defer cancel()
		r := &request{App: a, Context: ctx, Request: q, w: w, db: a.DB, data: M{}}
		defer r.recover()
		r.data["Config"] = r.one("SELECT *,EXISTS(SELECT FROM forum_logo) AS logo,EXISTS(SELECT FROM forum_favicon) AS favicon FROM config")
		r.en = r.cookie("lang") == "en"
		api := strings.HasPrefix(q.URL.Path, "/api/v1/")
		if !api && q.Method == "GET" && (q.URL.Query().Get("lang") == "en" || q.URL.Query().Get("lang") == "fa") {
			r.en = q.URL.Query().Get("lang") == "en"
		}
		if !api {
			r.csrf = r.cookie("csrf")
			if len(r.csrf) != 43 {
				r.csrf = random()
				r.set("csrf", r.csrf, 86400*30)
			}
			if tok := r.cookie("session"); tok != "" {
				users := r.rows(`SELECT u.id,u.name,role,avatar,u.verified,u.display,coalesce(u.muted_until>now(),false) AS muted FROM users u JOIN sessions s ON s.uid=u.id WHERE s.token=$1 AND s.expires>now() AND s.sso_from IS NULL AND NOT banned`, digest(tok))
				if len(users) > 0 {
					u := users[0]
					r.uid = u["id"].(int64)
					r.level = 1
					r.admin = u["role"] == "admin"
					if r.admin || u["role"] == "mod" {
						r.level = 2
					}
					r.data["Me"] = u
				}
			}
		}
		if q.Method == "POST" {
			limit := int64(4 << 20)
			if q.URL.Path == "/ai/run" && r.uid != 0 {
				limit = 22 << 20
			}
			if q.URL.Path == "/sound" && r.uid == 0 {
				denied()
			}
			if (q.URL.Path == "/files" || q.URL.Path == "/social") && r.uid != 0 {
				limit = 129 << 20
			}
			if q.URL.Path == "/sound" && r.uid != 0 {
				limit = (int64(r.data["Config"].(M)["media_mb"].(int32)) + 1) << 20
			}
			q.Body = http.MaxBytesReader(w, q.Body, limit)
			if api {
				if !equal(a.BotToken, strings.TrimPrefix(q.Header.Get("Authorization"), "Bearer ")) || !strings.HasPrefix(q.Header.Get("Authorization"), "Bearer ") || a.BotID == 0 {
					denied()
				}
				r.uid = r.id("SELECT id FROM users WHERE id=$1 AND role='bot' AND NOT banned", a.BotID)
				r.bot = true
			} else {
				if strings.HasPrefix(q.Header.Get("Content-Type"), "multipart/form-data") {
					if q.ParseMultipartForm(min(limit, 2<<20)) != nil {
						invalid()
					}
					defer q.MultipartForm.RemoveAll()
				} else if q.ParseForm() != nil {
					invalid()
				}
				if q.Header.Get("Sec-Fetch-Site") == "cross-site" || q.Header.Get("Sec-Fetch-Site") == "same-site" || !r.originOK() || !equal(r.csrf, q.PostForm.Get("csrf")) {
					fail(403, "صفحه را تازه کنید و دوباره تلاش کنید.", "Refresh the page and try again.")
				}
			}
			r.limit("write", 80)
		}
		r.tpl = r.library().Load(ctx, r.data)
		r.localize()
		r.checkPackage()
		r.loadScope()
		if r.accessGate() {
			return
		}
		h(r)
	}
}
func (r *request) recover() {
	e := recover()
	if e == nil {
		return
	}
	// A client leaving a page cancels its pending database work.
	if err, ok := e.(error); ok && errors.Is(err, context.Canceled) && errors.Is(r.Request.Context().Err(), context.Canceled) {
		return
	}
	p, ok := e.(problem)
	if !ok {
		var pe *pgconn.PgError
		if err, yes := e.(error); yes && errors.Is(err, context.DeadlineExceeded) {
			p = problem{503, "زمان درخواست به پایان رسید. وضعیت را بررسی کنید.", "Request timed out. Check the current status."}
		} else if yes && errors.Is(err, pgx.ErrNoRows) {
			p = problem{404, "پیدا نشد.", "Not found."}
		} else if yes && errors.As(err, &pe) && pe.Code == "23505" {
			p = problem{409, "این مورد قبلاً ثبت شده است.", "This entry already exists."}
		} else {
			slog.Error("request failed", "route", r.Pattern, "error", fmt.Sprint(e))
			p = problem{500, "خطای داخلی سرور", "Internal server error"}
		}
	}
	msg := r.tr(p.fa, p.en)
	if strings.HasPrefix(r.URL.Path, "/api/") {
		r.w.Header().Set("Content-Type", "application/json")
		r.w.WriteHeader(p.code)
		writeJSON(r, M{"error": msg})
		return
	}
	r.w.Header().Set("Content-Type", "text/html; charset=utf-8")
	r.w.WriteHeader(p.code)
	fmt.Fprintf(r.w, `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><main dir="auto" class="error panel"><img src="/static/logo.svg" width="48"><h2>%s</h2><a class="btn" href="/">%s</a> <a class="btn alt" href="/login">%s</a></main>`, template.HTMLEscapeString(msg), template.HTMLEscapeString(r.tr("خانه", "Home")), template.HTMLEscapeString(r.tr("ورود", "Sign in")))
}
func (r *request) render(view, title string) {
	d := r.data
	d["Messaging"] = r.has("messenger")
	secure := view == "messages" || view == "rooms" || view == "chat"
	d["SecureView"] = secure
	if secure {
		r.w.Header().Set("Referrer-Policy", "no-referrer")
		r.w.Header().Set("X-Robots-Tag", "noindex, noarchive")
		r.w.Header().Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; font-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
	}

	d["View"] = view
	if !secure {
		d["Widgets"] = r.library().Widgets(r.Context, view, r.loc.Code)
	}
	d["Title"] = title
	d["EN"] = r.en
	d["UID"] = r.uid
	d["Staff"] = r.level == 2
	d["Admin"] = r.admin
	d["Payments"] = r.Billing.active()
	d["EmailRecovery"] = r.Mailer != nil
	d["CSRF"] = r.csrf
	d["Path"] = r.URL.Path
	d["Here"] = r.URL.RequestURI()
	d["Base"] = r.Base
	q := r.URL.Query()
	q.Del("lang")
	d["Query"] = q.Get("q")
	d["Return"] = r.URL.Path
	if q.Encode() != "" {
		d["Return"] = r.URL.Path + "?" + q.Encode()
	}
	if d["Canonical"] == nil {
		d["Canonical"] = r.Base + r.URL.Path
	}
	if d["Desc"] == nil {
		c := d["Config"].(M)
		d["Desc"] = r.tr(c["intro_fa"].(string), c["intro_en"].(string))
	}

	if r.library().Policy("discovery", "showDiscovery", map[string]string{"scope": fmt.Sprint(len(r.scope)), "view": view}, len(r.scope) > 0) {
		r.summaries(view == "feed")
	}
	if view == "feed" {
		trending, _ := d["Trending"].([]M)
		leaders, _ := d["Leaders"].([]M)
		cfg := d["Config"].(M)
		d["ShowRail"] = len(trending)+len(leaders) > 0 || (r.library().Policy("sponsor", "showBanner", map[string]string{"label": fmt.Sprint(cfg["sponsor"]), "url": fmt.Sprint(cfg["sponsor_url"])}, cfg["sponsor"] != "" && cfg["sponsor_url"] != ""))
	}
	if r.uid > 0 {
		d["Unread"] = r.id(`SELECT (SELECT count(*) FROM notices n JOIN topics t ON t.id=n.tid JOIN categories c ON c.id=t.cid WHERE n.uid=$1 AND n.unread AND NOT t.hidden AND c.id=ANY($2::bigint[]))`, r.uid, r.scope)
		if r.has("messenger") {
			d["MailCount"] = r.id("SELECT count(*) FROM mail WHERE recipient=$1 AND unread AND NOT blocked_pair(sender,$1)", r.uid)
		}
		if r.Header.Get("Sec-GPC") != "1" {
			r.exec("UPDATE users SET seen=now() WHERE id=$1 AND NOT quiet_reading AND seen<now()-interval '3 minutes'", r.uid)
		}
	}
	var buf bytes.Buffer
	check(r.tpl.ExecuteTemplate(&buf, "base", d))
	r.w.Header().Set("Content-Type", "text/html; charset=utf-8")
	r.w.Header().Set("Content-Language", r.loc.Code)
	if len(r.loc.Labels) > 0 {
		r.w.Write([]byte(iconsFor(buf.String(), r.loc.Labels)))
	} else {
		buf.WriteTo(r.w)
	}
}
func pagination(r *request, more bool) {
	q := r.URL.Query()
	n := page(r)
	r.data["Page"] = n
	for _, l := range []struct {
		name string
		on   bool
		page int64
	}{{"Prev", n > 1, n - 1}, {"Next", more, n + 1}} {
		if l.on {
			q.Set("page", fmt.Sprint(l.page))
			r.data[l.name] = r.URL.Path + "?" + q.Encode()
		}
	}
}
func page(r *request) int64 { return min(max(num(r.URL.Query().Get("page")), 1), 1000000) }
func link(id int64) string  { return "/t/" + strconv.FormatInt(id, 10) }
func queryURL(href, key, v string) string {
	u, e := url.Parse(href)
	if e != nil {
		return "/"
	}
	q := u.Query()
	q.Del("page")
	if v == "" {
		q.Del(key)
	} else {
		q.Set(key, v)
	}
	u.RawQuery = q.Encode()
	return u.RequestURI()
}

func (r *request) originOK() bool {
	origin := r.Header.Get("Origin")
	if origin == "" || origin == r.Base {
		return true
	}
	// Allow direct local development; never infer a public origin from proxy headers.
	u, err := url.Parse(origin)
	if err != nil || u.Host != r.Host {
		return false
	}
	return u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1")
}

// Serve the reviewed client from the signed engine, only while enabled.
// The core owns /static/ and need not be rebuilt with this asset.
func conversationClient(r *request) {
	r.require()
	body, err := web.FS.ReadFile("static/conversations.js")
	check(err)
	r.w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	r.w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	r.w.Write(body)
}
