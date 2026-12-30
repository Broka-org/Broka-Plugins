// Package library implements the shared Broka and Messenger media policy.
package library

import (
	"broka/internal/catalog"
	"broka/internal/exchange"

	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type M = map[string]any
type Panel struct {
	Runtime    *Engine
	Templates  *template.Template
	Standalone bool
	DB         *pgxpool.Pool
	Admin      bool
	UID        int64
	Prefix     string
	Config     M
}

func (p Panel) names() (string, string, string, string) {
	return "config", "addons", "recordings", "audit"
}
func Enabled(c M, id string) bool {
	if v, ok := c["_features"].(map[string]bool); ok {
		return v[id]
	}
	switch list := c["extensions"].(type) {
	case []string:
		return slices.Contains(list, id)
	case []any:
		return slices.Contains(list, any(id))
	}
	return false
}
func (p Panel) Load(ctx context.Context, d M) *template.Template {
	t := p.attach(ctx, d)
	d["HasPlayer"] = Enabled(p.Config, "player")

	d["P"] = p.Prefix
	if p.UID != 0 && p.Policy("lab", "showLab", nil, true) {
		if u, e := url.Parse(os.Getenv("BROKA_LAB_URL")); e == nil && exchange.SafeURL(u.String()) && (u.Path == "" || u.Path == "/") {
			d["LabURL"] = u.String()
			d["LabSync"] = len(os.Getenv("BROKA_LAB_SYNC_KEY")) >= 32
		}
	}
	return t
}
func (p Panel) Management(ctx context.Context, d M, refresh bool) {
	_, addons, records, _ := p.names()
	rows, e := p.DB.Query(ctx, "SELECT id,version,digest FROM "+addons+" ORDER BY id")
	must(e)
	installed, err := pgx.CollectRows(rows, pgx.RowToMap)
	must(err)
	active := p.snapshot(ctx).entries
	var list []M
	for _, row := range installed {
		id := row["id"].(string)
		item, ok := active[id]
		if p.Standalone && !ok {
			continue
		}
		row["active"] = ok
		if ok {
			row["name"], row["english"] = item.Name, item.English
			blocked := []string{}
			for name, v := range active {
				if slices.Contains(v.Requires, id) {
					blocked = append(blocked, name)
				}
			}
			slices.Sort(blocked)
			row["blocked"] = blocked
		}
		list = append(list, row)
	}
	d["Installed"] = list
	d["CloudReady"] = Storage().Ready()
	d["Edge"], _ = CDN()
	d["AllowedHosts"] = os.Getenv("BROKA_MEDIA_HOSTS")
	d["RunningRelease"] = os.Getenv("BROKA_BUILD")
	d["CatalogReady"] = catalog.PackageSource() != ""
	var count, size int64
	must(p.DB.QueryRow(ctx, "SELECT count(*),COALESCE(sum(bytes),0) FROM "+records).Scan(&count, &size))
	d["ObjectCount"] = count
	d["Megabytes"] = fmt.Sprintf("%.1f", float64(size)/(1<<20))
	if refresh {
		p.catalog(ctx, d)
	}
}
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func (p Panel) Manage(ctx context.Context, r *http.Request) int {
	if !p.Admin {
		return 403
	}
	config, _, _, audit := p.names()
	action, id := r.PostFormValue("action"), r.PostFormValue("item")
	if action != "policy" {
		return p.changePackages(ctx, action, id, r.PostFormValue("digest"))
	}
	tx, e := p.DB.Begin(ctx)
	must(e)
	defer tx.Rollback(context.Background())
	id = "media"
	mode := r.PostFormValue("backend")
	size, e := strconv.Atoi(r.PostFormValue("size"))
	if e != nil || size < 1 || size > 32 || !(mode == "local" || mode == "s3" && Storage().Ready()) {
		return 422
	}
	_, e = tx.Exec(ctx, "UPDATE "+config+" SET storage=$1,remote_media=$2,media_mb=$3,library_members=$4", mode, r.PostFormValue("remote") == "on", size, r.PostFormValue("allow") == "on")
	must(e)
	_, e = tx.Exec(ctx, "INSERT INTO "+audit+"(uid,action,target) VALUES($1,$2,0)", p.UID, action+"."+id)
	must(e)
	must(tx.Commit(ctx))
	return 0
}

var uuid = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func (p Panel) visibility() string {
	people, policy := "users", `NOT u.banned AND u.listed AND NOT u.private_profile AND (NOT u.profile_members OR $1>0) AND NOT EXISTS(SELECT FROM relations WHERE kind='ignore' AND ((uid=$1 AND other=u.id) OR (uid=u.id AND other=$1)))`
	_, _, records, _ := p.names()
	return " FROM " + records + " a JOIN " + people + " u ON u.id=a.owner WHERE (a.owner=$1 OR ((" + policy + ") AND (a.audience='public' OR (a.audience='members' AND $1>0)))) AND (a.backend<>'link' OR $3) AND "
}
func (p Panel) lookup(ctx context.Context, filter string, value any) M {
	if !Enabled(p.Config, "player") {
		return nil
	}
	rows, e := p.DB.Query(ctx, "SELECT a.id::text,a.title,a.mime,a.backend,a.src,a.owner,a.audience,a.profile"+p.visibility()+filter, p.UID, value, p.Config["remote_media"])
	must(e)
	v, e := pgx.CollectRows(rows, pgx.RowToMap)
	must(e)
	if len(v) == 0 {
		return nil
	}
	m := v[0]
	m["video"] = strings.HasPrefix(m["mime"].(string), "video/")
	if m["backend"] == "link" {
		u, e := url.Parse(m["src"].(string))
		if e != nil || !Remote(m["src"].(string)) {
			return nil
		}
		m["external"] = u.Host
	}
	return m
}
func (p Panel) Track(ctx context.Context, uid int64) M {
	return p.lookup(ctx, "a.owner=$2 AND a.profile", uid)
}
func (p Panel) List(ctx context.Context, d M, id string) int {
	if id != "" {
		if !uuid.MatchString(id) {
			return 404
		}
		d["Selected"] = p.lookup(ctx, "a.id=$2", id)
		if d["Selected"].(M) == nil {
			return 404
		}
		return 0
	}
	if p.UID == 0 {
		return 401
	}
	_, _, records, _ := p.names()
	rows, e := p.DB.Query(ctx, "SELECT id::text,title,mime,backend,bytes,audience,profile,mime LIKE 'audio/%' AS audio FROM "+records+" WHERE owner=$1 ORDER BY created DESC LIMIT 100", p.UID)
	must(e)
	d["Recordings"], e = pgx.CollectRows(rows, pgx.RowToMap)
	must(e)
	d["CanUpload"] = p.Admin || p.Config["library_members"] == true
	return 0
}
func (p Panel) Play(ctx context.Context, w http.ResponseWriter, r *http.Request) int {
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		return 404
	}
	m := p.lookup(ctx, "a.id=$2", id)
	if m == nil {
		return 404
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "private, no-store")
	switch m["backend"] {
	case "link":
		http.Redirect(w, r, m["src"].(string), 307)
	case "s3":
		u := downloadURL(id)
		if u == "" {
			return 503
		}
		http.Redirect(w, r, u, 307)
	case "local":
		var size int64
		_, _, records, _ := p.names()
		if p.DB.QueryRow(ctx, "SELECT bytes FROM "+records+" WHERE id=$1 AND backend='local'", id).Scan(&size) != nil {
			return 404
		}
		w.Header().Set("Content-Type", m["mime"].(string))
		http.ServeContent(w, r, "media", time.Time{}, io.NewSectionReader(&blob{ctx: ctx, db: p.DB, table: records, id: id}, 0, size))
	default:
		return 404
	}
	return 0
}

var formats = map[string]string{".mp3": "audio/mpeg", ".mp4": "video/mp4", ".webm": "video/webm", ".weba": "audio/webm", ".m4a": "audio/mp4", ".wav": "audio/wav", ".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg", ".ogv": "video/ogg", ".flac": "audio/flac", ".aac": "audio/aac", ".mov": "video/quicktime", ".m4v": "video/mp4", ".mkv": "video/x-matroska", ".avi": "video/x-msvideo"}

func match(b []byte, m string) bool {
	if len(b) < 16 {
		return false
	}
	h := string(b[:4])
	t := string(b[8:12])
	switch m {
	case "video/mp4", "audio/mp4", "video/quicktime":
		return string(b[4:8]) == "ftyp"
	case "video/webm", "audio/webm", "video/x-matroska":
		return h == "\x1aE\xdf\xa3"
	case "audio/mpeg", "audio/aac":
		return h[:3] == "ID3" || b[0] == 255 && b[1]&224 == 224
	case "audio/ogg", "video/ogg":
		return h == "OggS"
	case "audio/flac":
		return h == "fLaC"
	case "audio/wav":
		return h == "RIFF" && t == "WAVE"
	case "video/x-msvideo":
		return h == "RIFF" && t == "AVI "
	}
	return false
}
func (p Panel) Change(ctx context.Context, r *http.Request) int {
	if p.UID == 0 {
		return 401
	}
	_, _, records, _ := p.names()
	op, id, audience := r.PostFormValue("action"), r.PostFormValue("id"), r.PostFormValue("audience")
	if op != "remove" && !slices.Contains([]string{"members", "public", "private"}, audience) {
		return 422
	}
	if op != "remove" && !Enabled(p.Config, "player") {
		return 403
	}
	tx, e := p.DB.Begin(ctx)
	must(e)
	defer tx.Rollback(context.Background())
	_, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('recordings'||$1::text,0))", strconv.FormatInt(p.UID, 10))
	must(e)
	if op == "add" {
		if !(p.Admin || p.Config["library_members"] == true) || r.PostFormValue("rights") != "on" {
			return 403
		}
		title := strings.TrimSpace(r.PostFormValue("title"))
		src := strings.TrimSpace(r.PostFormValue("link"))
		if title == "" || utf8.RuneCountInString(title) > 90 || !utf8.ValidString(title) || strings.ContainsRune(title, 0) || len(src) > 1500 {
			return 422
		}
		var count int
		var used int64
		must(tx.QueryRow(ctx, "SELECT count(*),COALESCE(sum(bytes),0) FROM "+records+" WHERE owner=$1", p.UID).Scan(&count, &used))
		if count >= 100 {
			return 429
		}
		var content []byte
		var mime string
		mode := p.Config["storage"].(string)
		file, h, err := r.FormFile("file")
		if err == nil {
			defer file.Close()
		}
		if src != "" {
			if err == nil || p.Config["remote_media"] != true || !Remote(src) {
				return 422
			}
			u, _ := url.Parse(src)
			mime = formats[strings.ToLower(path.Ext(u.Path))]
			if mime == "" {
				return 422
			}
			mode = "link"
		} else {
			if err != nil {
				return 422
			}
			must(tx.QueryRow(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", p.UID).Scan(new(int64)))
			var allowed bool
			must(tx.QueryRow(ctx, "SELECT allowed_file($1,$2,$3)", p.UID, strings.TrimPrefix(strings.ToLower(path.Ext(h.Filename)), "."), h.Size).Scan(&allowed))
			if !allowed {
				return 413
			}
			mime = formats[strings.ToLower(path.Ext(h.Filename))]
			max := int64(p.Config["media_mb"].(int32)) << 20
			if h.Size > max || used+h.Size > 256<<20 {
				return 413
			}
			content, e = io.ReadAll(io.LimitReader(file, max+1))
			if e != nil || !match(content, mime) {
				return 422
			}
		}
		size := len(content)
		var saved []byte
		if mode == "local" {
			saved = content
		}
		must(tx.QueryRow(ctx, "INSERT INTO "+records+"(owner,title,mime,src,backend,bytes,content,audience) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id::text", p.UID, title, mime, src, mode, size, saved, audience).Scan(&id))
		if mode == "s3" && Storage().change(ctx, "PUT", id, mime, content) != nil {
			return 503
		}
	} else {
		if !uuid.MatchString(id) {
			return 404
		}
		var backend, mime string
		e = tx.QueryRow(ctx, "SELECT backend,mime FROM "+records+" WHERE id=$1 AND owner=$2 FOR UPDATE", id, p.UID).Scan(&backend, &mime)
		if errors.Is(e, pgx.ErrNoRows) {
			return 404
		}
		must(e)
		switch op {
		case "remove":
			if backend == "s3" && Storage().change(ctx, "DELETE", id, "", nil) != nil {
				return 503
			}
			_, e = tx.Exec(ctx, "DELETE FROM "+records+" WHERE id=$1", id)
		case "save":
			profile := r.PostFormValue("profile") == "on"
			if profile {
				if !strings.HasPrefix(mime, "audio/") {
					return 422
				}
				_, e = tx.Exec(ctx, "UPDATE "+records+" SET profile=false WHERE owner=$1 AND profile", p.UID)
				must(e)
			}
			_, e = tx.Exec(ctx, "UPDATE "+records+" SET audience=$1,profile=$2 WHERE id=$3", audience, profile, id)
		default:
			return 422
		}
		must(e)
	}
	must(tx.Commit(ctx))
	return 0
}

// Labels are applied as plain text by the UI, never as HTML.
func Labels(raw string) (map[string]string, error) {
	labels := map[string]string{}
	if raw == "" {
		return labels, nil
	}
	if json.Unmarshal([]byte(raw), &labels) != nil || labels == nil || len(labels) > 250 {
		return nil, errors.New("invalid labels")
	}
	for k, v := range labels {
		if len(k) < 1 || len(k) > 300 || len(v) < 1 || len(v) > 380 {
			return nil, errors.New("invalid length")
		}
	}
	return labels, nil
}

// Cache at most one fragment per listener. PostgreSQL can slice EXTERNAL
// bytea values without decompressing or transferring the entire object.
type blob struct {
	ctx       context.Context
	db        *pgxpool.Pool
	table, id string
	start     int64
	block     []byte
}

func (b *blob) ReadAt(dst []byte, pos int64) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	n := 0
	for n < len(dst) {
		at := pos + int64(n)
		if at < b.start || at >= b.start+int64(len(b.block)) {
			b.start = at
			e := b.db.QueryRow(b.ctx, "SELECT substring(content FROM $1::int FOR 524288) FROM "+b.table+" WHERE id=$2", at+1, b.id).Scan(&b.block)
			if e != nil {
				return n, e
			}
			if len(b.block) == 0 {
				return n, io.EOF
			}
		}
		n += copy(dst[n:], b.block[at-b.start:])
	}
	return n, nil
}
