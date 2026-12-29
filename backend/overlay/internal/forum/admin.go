package forum

import "strings"

var icons = []string{"code-xml", "palette", "brain-circuit", "cpu", "gamepad-2", "briefcase-business", "coffee", "megaphone", "globe", "book-open", "music", "heart", "rocket", "messages-square"}
var colors = []string{"blue", "violet", "teal", "orange", "pink", "yellow", "sky", "green"}

func allowed(s string, pool []string) string {
	for _, v := range pool {
		if v == s {
			return s
		}
	}
	invalid()
	return ""
}
func admin(r *request) {
	r.staff()
	d := r.data
	section := r.URL.Query().Get("section")
	if section == "" {
		section = "reports"
		if r.admin {
			section = "overview"
		}
	}
	d["Section"] = section
	switch section {
	case "content":
		r.adminOnly()
		r.editorial()
	case "overview", "extensions", "interface":
		r.adminOnly()
		r.dashboard(section)
	case "studio":
		r.studio()
	case "batch":
		items := r.rows("SELECT id,title,locked,pinned FROM topics WHERE NOT hidden AND norm(title) LIKE '%'||norm($1)||'%' ORDER BY id DESC LIMIT 41 OFFSET $2", r.URL.Query().Get("q"), (page(r)-1)*40)
		d["Batch"] = items[:min(40, len(items))]
		pagination(r, len(items) > 40)
	case "teams":
		r.adminOnly()
		d["Teams"] = r.rows("SELECT * FROM teams ORDER BY id")
		d["Memberships"] = r.rows("SELECT m.uid,m.team,u.name,t.name AS team_name,m.expires FROM memberships m JOIN users u ON u.id=m.uid JOIN teams t ON t.id=m.team ORDER BY m.uid DESC LIMIT 100")
	case "reports":
		d["Queue"] = r.rows("SELECT p.id,p.body,p.root,p.created,(p.picture IS NOT NULL OR p.object_key IS NOT NULL) AS attached,ARRAY(SELECT id FROM media WHERE pid=p.id) AS media,t.title,u.name FROM posts p JOIN topics t ON t.id=p.tid JOIN users u ON u.id=p.uid WHERE p.pending ORDER BY p.id LIMIT 100")
		d["Reports"] = r.rows(`SELECT s.id,s.reason,s.at,p.id AS pid,p.tid,p.body,t.title,u.name FROM reports s JOIN posts p ON p.id=s.pid JOIN topics t ON t.id=p.tid JOIN users u ON u.id=s.uid WHERE NOT s.closed ORDER BY s.id DESC LIMIT 100`)
		d["Removed"] = r.rows("SELECT id,title FROM topics t WHERE hidden AND NOT EXISTS(SELECT FROM posts p WHERE p.tid=t.id AND root AND pending) ORDER BY id DESC LIMIT 50")
		d["RemovedPosts"] = r.rows("SELECT id,left(body,120) AS body FROM posts WHERE hidden AND NOT pending ORDER BY id DESC LIMIT 50")
	case "logs":
		d["Logs"] = r.rows("SELECT a.*,u.name FROM audit a JOIN users u ON u.id=a.uid ORDER BY a.id DESC LIMIT 200")
	case "users":
		r.adminOnly()
		users := r.rows("SELECT id,avatar,name,email,banned,role FROM users WHERE norm(name) LIKE '%'||norm($1)||'%' OR lower(email)=lower($1) ORDER BY id DESC LIMIT 41 OFFSET $2", r.URL.Query().Get("q"), (page(r)-1)*40)
		d["Batches"] = r.rows("SELECT b.id,u.name,b.created,cardinality(b.topics) AS n,cardinality(b.replies) AS m FROM spam_batches b JOIN users u ON u.id=b.target WHERE b.undone IS NULL ORDER BY b.id DESC LIMIT 100")
		d["Users"] = users[:min(40, len(users))]
		pagination(r, len(users) > 40)
	case "categories":
		r.adminOnly()
		d["Icons"] = icons
		d["Teams"] = r.rows("SELECT * FROM teams ORDER BY name")
		d["Colors"] = colors
	case "settings":
		r.adminOnly()
		d["Fields"] = r.rows("SELECT * FROM attributes ORDER BY id")
		d["Reactions"] = r.rows("SELECT * FROM reactions ORDER BY code")
	case "plugins":
		r.adminOnly()
		d["Plugins"] = r.rows(`SELECT i.*,count(d.id) FILTER(WHERE d.state='queued') AS pending,count(d.id) FILTER(WHERE d.state='failed') AS failed,count(d.id) FILTER(WHERE d.state='sent') AS sent FROM integrations i LEFT JOIN deliveries d ON d.plugin=i.name GROUP BY i.name ORDER BY i.name`)
		d["Transfers"] = r.rows("SELECT source,kind,count(*) AS n FROM legacy GROUP BY source,kind ORDER BY source,kind")
	default:
		missing()
	}
	d["Counts"] = r.one("SELECT (SELECT count(*) FROM users) AS members,(SELECT count(*) FROM topics WHERE NOT hidden) AS topics,(SELECT count(*) FROM posts WHERE NOT hidden) AS posts,(SELECT count(*) FROM reports WHERE NOT closed) AS reports")
	r.render("admin", r.tr("مدیریت انجمن", "Forum administration"))
}
func manage(r *request) {
	r.staff()
	action := r.PostFormValue("action")
	id := num(r.PostFormValue("id"))
	flag := func(k string) bool { return r.PostFormValue(k) == "on" }
	r.tx(func() {
		switch action {
		case "batch":
			r.bulk()
		case "approve", "reject":
			r.review(id, action == "approve")
		case "warn":
			days := num(r.PostFormValue("days"))
			points := num(r.PostFormValue("points"))
			if days > 365 || points > 100 || id == r.uid {
				invalid()
			}
			if r.exec("UPDATE users SET muted_until=CASE WHEN $2::int=0 THEN muted_until ELSE now()+$2::int*interval '1 day' END WHERE id=$1 AND role='member'", id, days) != 1 {
				denied()
			}
			r.exec("INSERT INTO warnings(uid,actor,reason,points) VALUES($1,$2,$3,$4)", id, r.uid, r.val("reason", 3, 500), points)
		case "close":
			r.exec("UPDATE reports SET closed=true WHERE id=$1", id)
		case "restore":
			r.exec("UPDATE topics SET hidden=false WHERE id=$1 AND NOT EXISTS(SELECT FROM posts WHERE tid=$1 AND pending AND root)", id)
		case "restore-post":
			tid := r.id("UPDATE posts SET hidden=false WHERE id=$1 AND hidden AND NOT pending RETURNING tid", id)
			r.exec("UPDATE topics SET replies=replies+1 WHERE id=$1", tid)
		default:
			r.adminOnly()
			switch action {
			case "edit-content":
				r.editContent(id)
			case "style", "challenge", "emoji", "toggle-emoji", "attribute", "toggle-field":
				r.customize(action, id)
			case "defaults", "channel", "branding", "logo", "favicon", "services":
				r.studioAction(action, id)
			case "clean-spam":
				id = r.cleanSpam(id)
			case "undo-spam":
				r.undoSpam(id)
			case "team":
				days := num(r.PostFormValue("days"))
				if !r.has("memberships") {
					days = 30
				}
				if days < 1 || days > 3650 {
					invalid()
				}
				id = r.id("INSERT INTO teams(name,price,days) VALUES($1,$2,$3) RETURNING id", r.val("name", 1, 50), r.val("price", 0, 120), days)
			case "grant", "remove":
				team := num(r.PostFormValue("team"))
				days := num(r.PostFormValue("days"))
				if days > 3650 {
					invalid()
				}
				if action == "remove" {
					r.exec("DELETE FROM memberships WHERE uid=$1 AND team=$2", id, team)
				} else {
					id = r.id("SELECT id FROM users WHERE lower(name)=lower($1) AND pass IS NOT NULL", r.val("name", 2, 40))
					r.exec("INSERT INTO memberships(uid,team,expires) VALUES($1,$2,now()+nullif($3::int,0)*interval '1 day') ON CONFLICT(uid,team) DO UPDATE SET expires=excluded.expires", id, team, days)
				}
			case "policy":
				if flag("require_email") && r.Mailer == nil {
					invalid()
				}
				url := r.val("sponsor_url", 0, 300)
				if url != "" {
					httpsLink(url)
				}
				r.exec("UPDATE config SET require_email=$1,blocked_words=$2,review_mode=$3,accent=$4,sponsor=CASE WHEN $7 THEN $5 ELSE sponsor END,sponsor_url=CASE WHEN $7 THEN $6 ELSE sponsor_url END", flag("require_email"), r.val("blocked", 0, 4000), allowed(r.PostFormValue("mode"), []string{"off", "all", "first"}), allowed(r.PostFormValue("accent"), []string{"blue", "purple", "teal", "rose"}), r.val("sponsor", 0, 120), url, r.has("sponsor"))
			case "unmute":
				r.exec("UPDATE users SET muted_until=null WHERE id=$1", id)
			case "config":
				r.exec("UPDATE config SET signup=$1,readonly=$2,notice=$3", flag("signup"), flag("readonly"), r.val("notice", 0, 400))
			case "user":
				if id == r.uid {
					denied()
				}
				role := allowed(r.PostFormValue("role"), []string{"member", "admin", "mod", "bot"})
				if r.exec("UPDATE users SET role=$2,banned=$3 WHERE id=$1 AND ((role='bot')=($2='bot')) AND (pass IS NOT NULL OR $2 IN ('member','bot'))", id, role, flag("banned")) == 0 {
					denied()
				}
				r.exec("DELETE FROM sessions WHERE uid=$1", id)
				r.exec("DELETE FROM challenges WHERE uid=$1", id)
			case "category":
				fa, en := r.val("fa", 1, 60), r.val("en", 1, 60)
				icon, color := allowed(r.PostFormValue("icon"), icons), allowed(r.PostFormValue("color"), colors)
				access := allowed(r.PostFormValue("access"), []string{"0", "1", "2"})
				position := num(r.PostFormValue("position"))
				if position > 100000 {
					invalid()
				}
				if id == 0 {
					id = r.id("INSERT INTO categories(fa,en,icon,color,position,access,archived) VALUES($1,$2,$3,$4,$5,$6::text::int,$7) RETURNING id", fa, en, icon, color, position, access, flag("archived"))
				} else {
					r.exec("UPDATE categories SET fa=$1,en=$2,icon=$3,color=$4,position=$5,access=$6::text::int,archived=$7 WHERE id=$8", fa, en, icon, color, position, access, flag("archived"), id)
				}
				if r.PostForm.Has("parent") {
					r.setAccess(id)
				}
			case "plugin", "retry":
				name := r.val("plugin", 1, 60)
				if action == "plugin" {
					r.exec("UPDATE integrations SET enabled=NOT enabled WHERE name=$1", name)
				} else {
					r.exec("UPDATE deliveries SET attempts=0,state='queued',due=now() WHERE plugin=$1 AND state='failed'", name)
				}
				action += " " + strings.TrimSpace(name)
			default:
				invalid()
			}
		}
		r.audit(action, id)
	})
	r.back()
}

func (r *request) setAccess(id int64) {
	parent := num(r.PostFormValue("parent"))
	readers, writers := num(r.PostFormValue("readers")), num(r.PostFormValue("writers"))
	// Serialize topology changes, so two simultaneous moves cannot create a cycle.
	r.exec("SELECT pg_advisory_xact_lock(4732011)")
	if parent > 0 {
		ancestors := r.rows(`WITH RECURSIVE a AS (SELECT id,parent FROM categories WHERE id=$1 UNION ALL SELECT c.id,c.parent FROM categories c JOIN a ON a.parent=c.id) SELECT id FROM a`, parent)
		if len(ancestors) == 0 || len(ancestors) > 20 {
			invalid()
		}
		for _, c := range ancestors {
			if c["id"] == id {
				invalid()
			}
		}
	}
	r.exec("UPDATE categories SET parent=nullif($2::bigint,0),readers=nullif($3::bigint,0),writers=nullif($4::bigint,0) WHERE id=$1", id, parent, readers, writers)
}
func (r *request) bulk() {
	action := allowed(r.PostFormValue("op"), []string{"hide", "lock", "unlock", "pin", "unpin", "move"})
	ids := r.PostForm["topic"]
	if len(ids) == 0 || len(ids) > 50 {
		invalid()
	}
	target := num(r.PostFormValue("target"))
	if action == "move" {
		r.id("SELECT id FROM categories WHERE id=$1", target)
	}
	for _, v := range ids {
		id := num(v)
		if id == 0 {
			invalid()
		}
		switch action {
		case "hide":
			r.exec("UPDATE topics SET hidden=true WHERE id=$1", id)
		case "lock", "unlock":
			r.exec("UPDATE topics SET locked=$2 WHERE id=$1", id, action == "lock")
		case "pin", "unpin":
			r.exec("UPDATE topics SET pinned=$2 WHERE id=$1", id, action == "pin")
		case "move":
			r.exec("UPDATE topics SET cid=$2 WHERE id=$1", id, target)
		}
		r.audit("batch-"+action, id)
	}
}
