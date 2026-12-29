package blog

import (
	"broka/internal/library"
	"context"
	"os"

	"github.com/jackc/pgx/v5"
)

func (p *page) has(id string) bool { return library.Enabled(p.d["Config"].(data), id) }
func (p *page) checkPackage() {
	switch p.Pattern {
	case "GET /sound", "POST /sound", "GET /play/{id}":
		guard(p.library().Gate("player", p.Pattern, map[string]string{"method": p.Method, "action": p.PostForm.Get("action")}))
	case "GET /feed.xml":
		guard(p.library().Gate("syndication", p.Pattern, map[string]string{"method": p.Method, "action": p.PostForm.Get("action")}))
	case "POST /p/{slug}":
		guard(p.library().Gate("comments", p.Pattern, map[string]string{"method": p.Method, "action": p.PostForm.Get("action")}))
	case "POST /studio":
		switch p.PostForm.Get("action") {
		case "moderate", "remove":
			guard(p.library().Gate("comments", p.Pattern, map[string]string{"method": p.Method, "action": p.PostForm.Get("action")}))
		case "retry":
			guard(p.library().Gate("bridge", p.Pattern, map[string]string{"method": p.Method, "action": p.PostForm.Get("action")}))
		}
	}
}

func (a *App) SetupPackages(ctx context.Context, tx pgx.Tx, uid int64) error {
	p := library.Panel{Admin: true, UID: uid, Templates: a.tpl, Blog: true}
	return p.Bootstrap(ctx, tx, os.Getenv("BROKA_PRESET"), os.Getenv("BROKA_BUILD"))
}

func (a *App) activeBridge(ctx context.Context) bool {
	var epoch int64
	if a.DB.QueryRow(ctx, "SELECT bundle_epoch FROM blog_settings WHERE sync AND 'bridge'=ANY(extensions)").Scan(&epoch) != nil {
		return false
	}
	p := library.Panel{Runtime: &a.packages, Templates: a.tpl, DB: a.DB, Blog: true, Config: data{"bundle_epoch": epoch}}
	return p.Active(ctx, "bridge")
}

func extensionPage(p *page) {
	p.limit("package", 100)
	guard(p.library().Page(p.Context(), p.Request, p.d, p.l.Code, p.d["CSRF"].(string)))
	if library.JSONResult(p.w, p.d) {
		return
	}
	if p.Method == "POST" {
		p.redirect("/x/" + p.PathValue("addon"))
		return
	}
	p.render("extension-page", p.d["ExtensionTitle"].(string))
}
