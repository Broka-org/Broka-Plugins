package forum

import (
	"broka/internal/library"
	"context"
	"net/http"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (r *request) has(id string) bool { return library.Enabled(r.data["Config"].(M), id) }
func (r *request) requirePackage(id string) {
	guard(r.library().Gate(id, r.Pattern, map[string]string{"method": r.Method, "action": r.PostForm.Get("action")}))
}
func (r *request) checkPackage() {
	pattern := r.Pattern
	switch pattern {
	case "GET /sound", "POST /sound", "GET /play/{id}":
		r.requirePackage("player")
	case "GET /feed.xml":
		r.requirePackage("syndication")
	case "GET /gallery":
		r.requirePackage("gallery")
	case "GET /library", "GET /download/{id}", "POST /resources/{id}":
		r.requirePackage("resources")
	case "GET /upgrades", "POST /checkout":
		r.requirePackage("memberships")
	case "GET /activity", "POST /collections":
		r.requirePackage("activity")
	case "GET /rooms", "POST /rooms", "GET /messages", "POST /messages", "GET /chat", "POST /chat":
		r.requirePackage("messenger")
	case "POST /t/{id}/action":
		switch r.PostForm.Get("action") {
		case "vote":
			r.requirePackage("polls")
		case "bookmark":
			r.requirePackage("bookmarks")
		}
	case "POST /p/{id}":
		if r.PostForm.Get("reaction") != "" {
			guard(r.library().Gate("reactions", pattern, map[string]string{"method": r.Method, "reaction": r.PostForm.Get("reaction")}))
		}
	case "POST /device":
		r.requirePackage("push")
	case "POST /admin":
		switch r.PostForm.Get("action") {
		case "policy":
			if r.has("sponsor") {
				r.requirePackage("sponsor")
			}
		case "channel", "chat-settings":
			r.requirePackage("messenger")
		case "team":
			if r.PostForm.Get("price") != "" {
				r.requirePackage("memberships")
			}
		case "emoji", "toggle-emoji":
			guard(r.library().Gate("reactions", pattern, map[string]string{"method": r.Method, "reaction": r.PostForm.Get("reaction")}))
		}
	}
	if strings.Contains(pattern, " /messages/") {
		r.requirePackage("messenger")
	}
	if strings.Contains(pattern, " /api/v1/topics") {
		r.requirePackage("api")
	}
	if pattern == "GET /{$}" || pattern == "GET /api/v1/topics" {
		q := r.URL.Query()
		if q.Get("filter") == "saved" {
			r.requirePackage("bookmarks")
		}
		if q.Get("poll") == "1" {
			r.requirePackage("polls")
		}
		for _, k := range []string{"minimum", "after", "titles", "by"} {
			if q.Get(k) != "" {
				guard(r.library().Gate("search", pattern, map[string]string{"by": q.Get("by"), "after": q.Get("after"), "minimum": q.Get("minimum"), "titles": q.Get("titles")}))
				break
			}
		}
	}
}

// Native webhook handlers do not pass through the page renderer.
func (a *App) withPackage(id string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		cfg := M{}
		var epoch int64
		if err := a.DB.QueryRow(q.Context(), "SELECT bundle_epoch FROM config").Scan(&epoch); err != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		cfg["bundle_epoch"] = epoch
		p := library.Panel{DB: a.DB, Config: cfg, Runtime: &a.packages, Templates: a.tpl}
		if !p.Active(q.Context(), id) {
			http.NotFound(w, q)
			return
		}
		h(w, q)
	}
}

func SetupPackages(ctx context.Context, tx pgx.Tx, uid int64) error {
	p := library.Panel{Admin: true, UID: uid, Templates: PackageTemplates()}
	preset, build := os.Getenv("BROKA_PRESET"), os.Getenv("BROKA_BUILD")
	suite := preset == "ai-suite" || os.Getenv("BROKA_AI_INSTALL") == "yes"
	if preset == "ai-suite" {
		preset = "modern"
	}
	if err := p.Bootstrap(ctx, tx, preset, build); err != nil {
		return err
	}
	if os.Getenv("BROKA_MESSAGES_INSTALL") == "yes" && preset != "*" {
		if err := p.Bootstrap(ctx, tx, "messenger", build); err != nil {
			return err
		}
	}
	if suite && preset != "*" {
		return p.Bootstrap(ctx, tx, "ai-suite", build)
	}
	return nil
}

func extensionPage(r *request) {
	r.limit("package", 100)
	guard(r.library().Page(r.Context, r.Request, r.data, r.loc.Code, r.csrf))
	if library.JSONResult(r.w, r.data) {
		return
	}
	if r.Method == "POST" {
		r.redirect("/x/" + r.PathValue("addon"))
		return
	}
	r.render("extension-page", r.data["ExtensionTitle"].(string))
}
