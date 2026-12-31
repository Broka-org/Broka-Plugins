package library

import (
	"broka/internal/catalog"
	"context"
	"encoding/json"
	"errors"

	"html/template"
	"net/http"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
)

// The engine belongs to one service, never to a process-global catalog.
// A successful mutation increments the database epoch in the same transaction.
type Engine struct {
	mu     sync.Mutex
	cached *snapshot
}
type entry struct {
	engine []byte
	catalog.Item
	Bundle  catalog.Bundle
	raw     []byte
	queries map[string]string
	rules   M
	program *program
}
type snapshot struct {
	epoch    int64
	entries  map[string]entry
	styles   map[string][2]string
	features map[string]bool
	tpl      *template.Template
}
type pin struct {
	Revision int64
	Digest   string
}
type reader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func (p Panel) product() string {
	if p.Standalone {
		return "messenger"
	}
	return "forum"
}
func (p Panel) read(ctx context.Context, db reader) (map[string]entry, error) {
	_, table, _, _ := p.names()
	rows, e := db.Query(ctx, "SELECT id,version,digest,payload,receipt FROM "+table+" WHERE NOT disabled")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[string]entry{}
	for rows.Next() {
		var id, digest string
		var version int64
		var raw, receipt []byte
		if err := rows.Scan(&id, &version, &digest, &raw, &receipt); err != nil {
			return nil, err
		}
		idx, e := catalog.Decode(receipt, catalog.Key())
		i, ok := idx.Find(id)
		if e != nil || !ok || !(i.Supports(p.product()) || p.Standalone && i.Supports("forum")) || i.Revision != version || i.SHA256 != digest || i.Bytes != int64(len(raw)) || sum(raw) != digest {
			continue
		}
		pack, e := i.Unpack(raw)
		row := entry{Item: i, Bundle: pack}
		if e == nil && row.validate() == nil {
			out[id] = row
		}
	}
	return out, rows.Err()
}

var incompatible = errors.New("incompatible packages")

func (p Panel) compile(items map[string]entry) (*snapshot, error) {
	t, e := p.Templates.Clone()
	if e != nil {
		return nil, e
	}
	s := &snapshot{tpl: t, styles: map[string][2]string{}, features: map[string]bool{}, entries: map[string]entry{}}
	// The base template holds empty named slots. Disallow overrides of the host,
	// templates from other packages, and duplicates within this product.
	for id, pack := range items {
		if !pack.Supports(p.product()) {
			continue
		}
		if e := pack.validate(); e != nil {
			return nil, e
		}
		program, err := compileProgram(pack.Bundle)
		if err != nil {
			return nil, err
		}
		pack.program = program
		if program != nil {
			pack.rules = M{}
			for key, val := range program.hooks {
				if strings.HasPrefix(key, "rule.") {
					name := strings.TrimPrefix(key, "rule.")
					if n, e := strconv.ParseFloat(val, 64); e == nil {
						pack.rules[name] = n
					} else {
						pack.rules[name] = val
					}
				}
			}
		}
		pack.raw = nil
		s.entries[id] = pack
		for _, dep := range pack.Requires {
			if _, ok := items[dep]; !ok {
				return nil, incompatible
			}
		}
		if pack.Kind == "style" {
			s.styles[id] = [2]string{pack.Name, pack.English}
			continue
		}
		if id == "lab" {
			var v struct {
				Consent, Limit int
				Sources        []string
				Transfer       string
			}
			if json.Unmarshal(pack.Bundle.Files["policy.json"], &v) != nil || v.Consent != 1 || v.Transfer != "manual" || v.Limit != 30 || !slices.Equal(v.Sources, []string{"own_public_posts"}) {
				return nil, incompatible
			}
		}
		for _, file := range []string{"shared.html", p.product() + ".html"} {
			src, ok := pack.Bundle.Files[file]
			if !ok {
				continue
			}
			tmp, err := p.Templates.Clone()
			if err != nil {
				return nil, err
			}
			if _, err = tmp.New("_bundle").Parse(string(src)); err != nil {
				return nil, err
			}
			for _, v := range tmp.Templates() {
				if v.Name() == "_bundle" {
					continue
				}
				base := p.Templates.Lookup(v.Name())
				if base != nil && v.Tree.Root.String() == base.Tree.Root.String() {
					continue
				}
				if base == nil || base.Tree.Root.String() != "" || t.Lookup(v.Name()).Tree.Root.String() != "" || !strings.HasPrefix(v.Name(), "ext-"+id+"-") {
					return nil, incompatible
				}
				if _, e = t.AddParseTree(v.Name(), v.Tree.Copy()); e != nil {
					return nil, e
				}
			}
		}
		s.features[id] = true
	}
	if p.Standalone {
		s.features["messenger"] = true
	}
	return s, nil
}
func (p Panel) snapshot(ctx context.Context) *snapshot {
	s, err := p.readSnapshot(ctx)
	must(err)
	return s
}

func (p Panel) readSnapshot(ctx context.Context) (*snapshot, error) {
	engine := p.Runtime
	engine.mu.Lock()
	defer engine.mu.Unlock()
	epoch, _ := p.Config["bundle_epoch"].(int64)
	if engine.cached != nil && engine.cached.epoch == epoch {
		return engine.cached, nil
	}
	items, e := p.read(ctx, p.DB)
	if e != nil {
		return nil, e
	}
	// Lose only packages with missing prerequisites if the database was damaged.
	for changed := true; changed; {
		changed = false
		for id, v := range items {
			for _, d := range v.Requires {
				if _, ok := items[d]; !ok {
					delete(items, id)
					changed = true
					break
				}
			}
		}
	}
	s, e := p.compile(items)
	if e != nil {
		s, e = p.compile(map[string]entry{})
		if e != nil {
			return nil, e
		}
	}
	s.epoch = epoch
	if engine.cached == nil || epoch > engine.cached.epoch {
		engine.cached = s
	}
	return s, nil
}

func (p Panel) attach(ctx context.Context, d M) *template.Template {
	s := p.snapshot(ctx)
	p.Config["_packs"] = s.entries
	p.Config["_styles"] = s.styles
	p.Config["_features"] = s.features
	d["Features"] = s.features
	d["Epoch"] = s.epoch
	d["Packages"] = s.entries
	d["ExtensionMenu"] = p.Menu()
	return s.tpl
}

func (p Panel) Asset(ctx context.Context, w http.ResponseWriter, id, file string) int {
	if id == "" {
		switch file {
		case "classic.css":
			id, file = "classic", "style.css"
		case "player.js":
			id, file = "player", "plugin.js"
		default:
			return 404
		}
	}
	pack, ok := p.snapshot(ctx).entries[id]
	b := pack.Bundle.Files[file]
	kind := catalog.Types[path.Ext(file)]
	if !ok || kind == "" || len(b) == 0 {
		return 404
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", `"`+pack.SHA256+"-"+file+`"`)
	w.Write(b)
	return 0
}

func (p Panel) stage(ctx context.Context, id, digest string) (catalog.Index, []byte, map[string]entry, int) {
	base := catalog.PackageSource()
	receipt, e := catalog.Fetch(ctx, base, "catalog.json", 256<<10)
	if e != nil {
		return catalog.Index{}, nil, nil, 503
	}
	idx, e := catalog.Decode(receipt, catalog.Key())
	if e != nil {
		return idx, nil, nil, 503
	}
	todo := map[string]entry{}
	var size int64
	var get func(string) int
	get = func(key string) int {
		if _, ok := todo[key]; ok {
			return 0
		}
		i, ok := idx.Find(key)
		if !ok || !i.Supports(p.product()) {
			return 409
		}
		size += i.Bytes
		if size > 32<<20 {
			return 413
		}
		raw, e := i.Get(ctx, base)
		if e != nil {
			return 422
		}
		pack, e := i.Unpack(raw)
		if e != nil {
			return 422
		}
		todo[key] = entry{Item: i, Bundle: pack, raw: raw}
		for _, dep := range i.Requires {
			if n := get(dep); n != 0 {
				return n
			}
		}
		return 0
	}
	if id == "*" {
		if digest != sum(receipt) {
			return idx, nil, nil, 409
		}
		for _, i := range idx.Items {
			if i.Supports(p.product()) {
				if n := get(i.ID); n != 0 {
					return idx, nil, nil, n
				}
			}
		}
	} else {
		i, ok := idx.Find(id)
		if !ok || digest != i.SHA256 {
			return idx, nil, nil, 409
		}
		if n := get(id); n != 0 {
			return idx, nil, nil, n
		}
	}
	if len(todo) == 0 {
		return idx, nil, nil, 409
	}
	if !p.Standalone {
		for name, v := range todo {
			if v.Engine {
				engine, ok := idx.Find(p.product() + "-engine")
				if !ok || engine.Kind != "runtime" {
					return idx, nil, nil, 409
				}
				v.engine, e = engine.Get(ctx, base)
				if e != nil {
					return idx, nil, nil, 422
				}
				todo[name] = v
				break
			}
		}
	}
	return idx, receipt, todo, 0
}

func (p Panel) changePackages(ctx context.Context, action, id, digest string) int {
	var idx catalog.Index
	var receipt []byte
	var todo map[string]entry
	if action == "install" {
		var status int
		idx, receipt, todo, status = p.stage(ctx, id, digest)
		if status != 0 {
			return status
		}
	}
	tx, e := p.DB.Begin(ctx)
	must(e)
	defer tx.Rollback(context.Background())
	if n := p.apply(ctx, tx, action, id, idx, receipt, todo); n != 0 {
		return n
	}
	must(tx.Commit(ctx))
	return 0
}

// Bootstrap runs only in the initial owner's transaction. A failed preset
// cannot strand a partially created owner or change an existing site.
func (p Panel) Bootstrap(ctx context.Context, tx pgx.Tx, id, version string) error {
	if id == "" || id == "plain" {
		return nil
	}

	receipt, e := catalog.Fetch(ctx, catalog.PackageSource(), "catalog.json", 256<<10)
	if e != nil {
		return e
	}
	idx, e := catalog.Decode(receipt, catalog.Key())
	if e != nil {
		return incompatible
	}
	if catalog.Source() == catalog.PackageSource() && strconv.FormatInt(idx.Version, 10) != version {
		return incompatible
	}
	digest := sum(receipt)
	if id != "*" {
		v, ok := idx.Find(id)
		if !ok || v.Kind != "style" && id != "ai-suite" {
			return incompatible
		}
		digest = v.SHA256
	}
	staged, proof, todo, status := p.stage(ctx, id, digest)
	if status != 0 || sum(proof) != sum(receipt) {
		return incompatible
	}
	if p.apply(ctx, tx, "install", id, staged, proof, todo) != 0 {
		return incompatible
	}
	if id != "*" && id != "ai-suite" {
		config, _, _, _ := p.names()
		_, e = tx.Exec(ctx, "UPDATE "+config+" SET display=jsonb_set(display::jsonb,'{layout}',to_jsonb($1::text))::text", id)
	}
	return e
}

func (p Panel) apply(ctx context.Context, tx pgx.Tx, action, id string, idx catalog.Index, receipt []byte, todo map[string]entry) int {
	config, addons, _, audit := p.names()
	var current int64
	var history map[string]pin
	must(tx.QueryRow(ctx, "SELECT catalog_version,package_history FROM "+config+" FOR UPDATE").Scan(&current, &history))
	installed, e := p.read(ctx, tx)
	must(e)
	changes := []string{}
	switch action {
	case "install":
		if idx.Version < current {
			return 409
		}
		current = idx.Version
		for name, v := range todo {
			old := history[name]
			if old.Revision > v.Revision || old.Revision == v.Revision && old.Digest != v.SHA256 {
				return 409
			}
			if prev, ok := installed[name]; ok && prev.SHA256 == v.SHA256 && prev.Revision == v.Revision {
				continue
			}
			history[name] = pin{v.Revision, v.SHA256}
			installed[name] = v
			changes = append(changes, name)
			_, e = tx.Exec(ctx, "INSERT INTO "+addons+"(id,version,digest,payload,receipt) VALUES($1,$2,$3,$4,$5) ON CONFLICT(id) DO UPDATE SET disabled=false,version=excluded.version,digest=excluded.digest,payload=excluded.payload,receipt=excluded.receipt", name, v.Revision, v.SHA256, v.raw, receipt)
			must(e)
		}
	case "enable":
		if p.Standalone {
			return 403
		}
		tag, err := tx.Exec(ctx, "UPDATE "+addons+" SET disabled=false WHERE id=$1 AND disabled", id)
		must(err)
		if tag.RowsAffected() != 1 {
			return 409
		}
		installed, e = p.read(ctx, tx)
		must(e)
		if _, ok := installed[id]; !ok {
			return 409
		}
		changes = append(changes, id)
	case "disable", "remove":
		if action == "disable" && p.Standalone {
			return 403
		}
		if p.Standalone {
			if v, ok := installed[id]; !ok || !v.Supports("messenger") {
				return 403
			}
		}
		for _, v := range installed {
			if slices.Contains(v.Requires, id) {
				return 409
			}
		}
		sql := "DELETE FROM " + addons + " WHERE id=$1"
		if action == "disable" {
			sql = "UPDATE " + addons + " SET disabled=true WHERE id=$1 AND NOT disabled"
		}
		tag, err := tx.Exec(ctx, sql, id)
		must(err)
		if tag.RowsAffected() != 1 {
			return 404
		}
		if id == "push" {
			_, e = tx.Exec(ctx, "DELETE FROM push_queue")
			must(e)
		}
		delete(installed, id)
		changes = append(changes, id)
	default:
		return 422
	}
	if !p.Standalone {
		table := "package_engine"
		needed := false
		for _, v := range installed {
			if v.Engine {
				needed = true
				break
			}
		}
		if !needed {
			_, e = tx.Exec(ctx, "UPDATE "+table+" SET sleeping=true")
			must(e)
			_, e = tx.Exec(ctx, "DELETE FROM "+table+" WHERE NOT EXISTS(SELECT FROM "+addons+" WHERE disabled)")
			must(e)
		} else {
			for _, v := range todo {
				if len(v.engine) == 0 {
					continue
				}
				artifact, _ := idx.Find(p.product() + "-engine")
				tag, err := tx.Exec(ctx, "INSERT INTO "+table+"(version,digest,proof,artifact) VALUES($1,$2,$3,$4) ON CONFLICT(singleton) DO UPDATE SET version=excluded.version,digest=excluded.digest,proof=excluded.proof,artifact=excluded.artifact WHERE "+table+".version<excluded.version OR ("+table+".version=excluded.version AND "+table+".digest=excluded.digest)", idx.Version, artifact.SHA256, receipt, v.engine)
				must(err)
				if tag.RowsAffected() != 1 {
					return 409
				}
				break
			}
		}
	}
	if !p.Standalone {
		for _, v := range installed {
			if v.Engine {
				tag, err := tx.Exec(ctx, "UPDATE package_engine SET sleeping=false WHERE version>=16")
				must(err)
				if tag.RowsAffected() != 1 {
					return 409
				}
				break
			}
		}
	}
	if _, err := p.compile(installed); err != nil {
		return 422
	}
	names := make([]string, 0, len(installed))
	for name := range installed {
		names = append(names, name)
	}
	sort.Strings(names)
	_, e = tx.Exec(ctx, "UPDATE "+config+" SET bundle_epoch=bundle_epoch+1, extensions=$1,catalog_version=$2,package_history=$3", names, current, history)
	must(e)
	for _, name := range changes {
		_, e = tx.Exec(ctx, "INSERT INTO "+audit+"(uid,action,target) VALUES($1,$2,0)", p.UID, action+"."+name)
		must(e)
	}

	return 0
}

func (p Panel) catalog(ctx context.Context, d M) {
	receipt, e := catalog.Fetch(ctx, catalog.PackageSource(), "catalog.json", 256<<10)
	x, err := catalog.Decode(receipt, catalog.Key())
	if e != nil || err != nil || x.Version < p.Config["catalog_version"].(int64) {
		d["Unverified"] = true
		return
	}
	list := []catalog.Item{}
	for _, a := range x.Items {
		if a.Supports(p.product()) {
			list = append(list, a)
		}
	}
	if item, ok := x.Find(p.product() + "-engine"); ok && !p.Standalone {
		table := "package_engine"
		var digest string
		err := p.DB.QueryRow(ctx, "SELECT digest FROM "+table).Scan(&digest)
		if err == nil || errors.Is(err, pgx.ErrNoRows) {
			d["EngineUpdate"] = digest != item.SHA256
		}
	}
	d["Available"] = list
	d["Release"] = x.Version
	d["CatalogDigest"] = sum(receipt)
	d["Product"] = p.product()
}

// Only bounded values and known adapter commands are interpreted by the host.
func (e *entry) validate() error {
	if b, ok := e.Bundle.Files["queries.json"]; ok {
		if json.Unmarshal(b, &e.queries) != nil {
			return incompatible
		}
		for name, query := range e.queries {
			if sum([]byte(query)) != approvedReads[e.ID+"/"+name] {
				return incompatible
			}
		}
	}
	for k := range approvedReads {
		id, name, _ := strings.Cut(k, "/")
		if e.ID == id && e.queries[name] == "" {
			return incompatible
		}
	}
	if b, ok := e.Bundle.Files["rules.json"]; ok {
		if json.Unmarshal(b, &e.rules) != nil || e.rules == nil {
			return incompatible
		}
	}
	return nil
}

// Query returns a pinned, parameterized read from the current verified snapshot.
func (p Panel) Query(id, key string) string {
	packs, _ := p.Config["_packs"].(map[string]entry)
	q := packs[id].queries[key]
	if q == "" {
		panic(incompatible)
	}
	return q
}
func (p Panel) rule(id, key string) any {
	packs, _ := p.Config["_packs"].(map[string]entry)
	return packs[id].rules[key]
}

func (p Panel) Rule(id, key string, limit int) int {
	v, _ := p.rule(id, key).(float64)
	if int(v) < 2 || v > float64(limit) {
		return limit
	}
	return int(v)
}

// ValidatePackages checks a complete product catalog without starting a server.
func (p Panel) ValidatePackages(items []catalog.Item, payloads map[string][]byte) error {
	set := map[string]entry{}
	for _, i := range items {
		if !i.Supports(p.product()) {
			continue
		}
		b, err := i.Unpack(payloads[i.ID])
		if err != nil {
			return err
		}
		set[i.ID] = entry{Item: i, Bundle: b}
	}
	_, err := p.compile(set)
	return err
}

// Active is for non-HTTP workers. Use the same verified snapshot as the UI.
func (p Panel) Active(ctx context.Context, id string) bool {
	s, err := p.readSnapshot(ctx)
	return err == nil && s.features[id]
}
