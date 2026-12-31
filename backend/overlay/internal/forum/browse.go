package forum

import (
	"fmt"
	"strings"
	"time"
)

const perPage = 18
const topicCols = `t.id,t.title,t.kind,t.prefix,t.score,t.featured,t.closes,t.tags,t.created,t.active,t.pinned,t.locked,t.answer,t.views,t.replies,t.uid,t.cid,u.name,u.avatar,c.fa,c.en,c.color,c.icon,c.access,c.archived`
const joins = ` FROM topics t JOIN users u ON t.uid=u.id JOIN categories c ON c.id=t.cid `
const visible = ` NOT t.hidden AND c.id=ANY($1::bigint[]) `

func topicList(r *request) []M {
	q := r.URL.Query()
	cat, author, tag, tab, filter := num(q.Get("category")), num(q.Get("author")), strings.TrimSpace(q.Get("tag")), q.Get("tab"), q.Get("filter")
	search := strings.TrimSpace(q.Get("q"))
	if len(search) > 400 || len(tag) > 150 {
		invalid()
	}
	if r.uid == 0 && (filter == "mine" || filter == "saved" || filter == "watching") {
		r.require()
	}
	args := []any{r.scope, r.uid}
	sql := "SELECT " + topicCols + ", EXISTS(SELECT FROM bookmarks b WHERE b.uid=$2 AND b.tid=t.id) AS saved, (SELECT min(p.id) FROM progress g JOIN posts p ON p.tid=g.tid AND p.id>g.pid AND NOT p.hidden AND p.uid<>g.uid WHERE g.uid=$2 AND g.tid=t.id) AS unread" + joins + "WHERE" + visible
	add := func(clause string, value any) {
		args = append(args, value)
		sql += " AND " + strings.ReplaceAll(clause, "?", fmt.Sprintf("$%d", len(args)))
	}
	if r.uid > 0 && r.level < 2 {
		sql += " AND NOT EXISTS(SELECT FROM relations WHERE uid=$2 AND other=t.uid AND kind IN ('ignore','block'))"
	}
	if k := q.Get("kind"); k != "" {
		add("t.kind=?", allowed(k, []string{"discussion", "question", "suggestion", "article"}))
	}
	if pref := q.Get("prefix"); pref != "" {
		add("norm(t.prefix)=norm(?)", pref)
	}
	if by := strings.TrimSpace(q.Get("by")); by != "" {
		add("lower(u.name)=lower(?)", by)
	}
	if n := num(q.Get("minimum")); n > 0 {
		add("t.replies>=?::bigint", n)
	}
	if after := q.Get("after"); after != "" {
		when, e := time.Parse("2006-01-02", after)
		if e != nil {
			invalid()
		}
		add("t.created>=?", when)
	}
	if q.Get("featured") == "1" {
		sql += " AND t.featured"
	}
	switch filter {
	case "saved":
		sql += " AND EXISTS(SELECT FROM bookmarks b WHERE b.uid=$2 AND b.tid=t.id)"
	case "watching":
		sql += " AND EXISTS(SELECT FROM watches w WHERE w.uid=$2 AND w.tid=t.id)"
	case "mine":
		author = r.uid
	}
	if cat > 0 {
		add("t.cid=?", cat)
		r.data["Category"] = r.one("SELECT * FROM categories WHERE id=$1 AND id=ANY($2::bigint[])", cat, r.scope)
	}
	if author > 0 {
		add("t.uid=?", author)
	}
	if tag != "" {
		add("t.tags @> ARRAY[?::text]", tag)
	}
	if search != "" && q.Get("titles") == "1" {
		add("position(norm(?) in norm(t.title))>0", search)
	} else if search != "" {
		add(`(norm(t.title) LIKE '%'||replace(replace(replace(norm(?),'!','!!'),'%','!%'),'_','!_')||'%' ESCAPE '!' OR t.tags @> ARRAY[?::text] OR t.id IN(SELECT p.tid FROM posts p WHERE NOT p.hidden AND p.search @@ websearch_to_tsquery('simple',norm(?))))`, search)
	}
	order := "t.pinned DESC,t.active DESC,t.id DESC"
	switch tab {
	case "votes":
		sql += " AND t.kind='suggestion'"
		order = "t.score DESC,t.id DESC"
	case "hot":
		order = "t.replies DESC,t.views DESC,t.id DESC"
	case "unanswered":
		sql += " AND t.replies=0"
	case "solved":
		sql += " AND t.answer IS NOT NULL"
	case "new":
		order = "t.created DESC,t.id DESC"
	}
	if q.Get("period") == "week" {
		sql += " AND t.active>now()-interval '7 days'"
	}
	if q.Get("period") == "day" {
		sql += " AND t.active>now()-interval '1 day'"
	}
	if q.Get("poll") == "1" {
		sql += " AND cardinality(t.poll)>0"
	}
	sql += fmt.Sprintf(" ORDER BY %s LIMIT %d OFFSET %d", order, perPage+1, (page(r)-1)*perPage)
	rows := r.rows(sql, args...)
	pagination(r, len(rows) > perPage)
	r.data["CatID"] = cat
	r.data["Tab"] = tab
	r.data["Filter"] = filter
	r.data["Tag"] = tag
	r.data["Period"] = q.Get("period")
	r.data["PollOnly"] = q.Get("poll") == "1"
	return rows[:min(perPage, len(rows))]
}
func feed(r *request) {
	q := r.URL.Query()
	if r.uid == 0 && q.Get("filter") != "" {
		r.redirect("/login?next=/?filter=" + q.Get("filter"))
		return
	}
	topics := topicList(r)
	r.data["Topics"] = topics
	r.data["FreshFeed"] = len(topics) == 0 && page(r) == 1 && len(q.Get("tab")) == 0 && q.Get("period") == "" && !q.Has("poll")
	if r.uid > 0 {
		r.data["SaveQuery"] = searchFilters(r.URL.RequestURI())
	}
	r.data["Queued"] = q.Has("queued")
	r.data["Kind"] = q.Get("kind")
	if r.data["Category"] != nil && r.uid > 0 {
		r.data["Subscribed"] = r.one("SELECT EXISTS(SELECT FROM category_watches WHERE uid=$1 AND cid=$2) AS yes", r.uid, r.data["CatID"])["yes"]
	}
	title := r.tr("خانه انجمن", "Forum home")
	switch {
	case q.Get("filter") == "saved":
		title = r.tr("نشان‌شده‌ها", "Bookmarks")
	case q.Get("filter") == "watching":
		title = r.tr("دنبال‌شده‌ها", "Watching")
	case q.Get("filter") == "mine":
		title = r.tr("گفتگوهای من", "My discussions")
	case q.Get("q") != "":
		title = r.tr("جستجو برای «", "Search for “") + q.Get("q") + r.tr("»", "”")
	case q.Get("tag") != "":
		title = "#" + q.Get("tag")
	case r.data["Category"] != nil:
		c := r.data["Category"].(M)
		title = r.tr(c["fa"].(string), c["en"].(string))
		if r.public[c["id"].(int64)] {
			r.data["Canonical"] = fmt.Sprintf("%s/?category=%v", r.Base, c["id"])
		}
	case q.Get("featured") == "1":
		title = r.tr("برگزیده‌های تحریریه", "Featured content")
	case q.Has("kind") || q.Has("prefix") || q.Has("after") || q.Has("minimum") || q.Has("by"):
		title = r.tr("نتایج جستجوی پیشرفته", "Advanced results")
	case q.Get("author") != "":
		title = r.tr("گفتگوهای کاربر", "Member discussions")
	default:
		r.data["Home"] = true
	}
	r.data["Index"] = (len(q) == 0 || (len(q) == 1 && q.Has("category"))) && q.Get("q") == "" && q.Get("filter") == "" && q.Get("tag") == "" && q.Get("author") == "" && q.Get("tab") == "" && q.Get("period") == "" && q.Get("poll") == "" && page(r) == 1 && (r.data["Category"] == nil || r.data["Canonical"] != nil)
	r.render("feed", title)
}
func leaders(r *request, limit, offset int64, q string) []M {
	return r.rows(`WITH visible_posts AS (
 SELECT p.uid,p.id,t.answer FROM posts p JOIN topics t ON t.id=p.tid WHERE NOT p.hidden AND NOT p.pending AND NOT t.hidden AND t.cid=ANY($1::bigint[]) AND NOT blocked_pair(t.uid,$5)),
 scores AS (SELECT uid,sum(points)::bigint score FROM (
 SELECT uid, 1 + CASE WHEN answer=id THEN 10 ELSE 0 END points FROM visible_posts
 UNION ALL SELECT p.uid,coalesce(v.points,1) FROM visible_posts p JOIN likes l ON l.pid=p.id AND l.uid<>p.uid JOIN users u ON u.id=l.uid LEFT JOIN reaction_values v ON v.kind='topic' AND v.code=l.reaction WHERE NOT u.banned AND NOT blocked_pair(l.uid,$5)
 UNION ALL SELECT s.uid,coalesce(v.points,1) FROM social s JOIN social_reactions z ON z.entry=s.id AND z.uid<>s.uid JOIN users u ON u.id=z.uid LEFT JOIN reaction_values v ON v.kind='social' AND v.code=z.emoji WHERE NOT u.banned AND NOT blocked_pair(z.uid,$5) AND social_visible(s,$5,$1)
 ) events GROUP BY uid)
 SELECT u.id,u.name,u.avatar,u.role,u.bio,coalesce(s.score,0) AS score FROM users u LEFT JOIN scores s ON s.uid=u.id WHERE NOT u.banned AND u.listed AND u.directory AND NOT u.private_profile AND (NOT u.profile_members OR $5>0) AND NOT EXISTS(SELECT FROM relations WHERE kind IN ('ignore','block') AND ((uid=u.id AND other=$5) OR (uid=$5 AND other=u.id))) AND norm(u.name) LIKE '%'||norm($2)||'%' ORDER BY score DESC,u.id LIMIT $3 OFFSET $4`, r.scope, q, limit, offset, r.uid)
}
func categories(r *request) {
	r.data["Items"] = r.rows(`SELECT c.*,count(t.id) AS n,coalesce(sum(t.replies),0) AS replies FROM categories c LEFT JOIN topics t ON t.cid=c.id AND NOT t.hidden WHERE c.id=ANY($1::bigint[]) GROUP BY c.id ORDER BY c.position,c.id`, r.scope)
	r.render("categories", r.tr("دسته‌بندی‌ها", "Categories"))
}
func members(r *request) {
	if r.data["Config"].(M)["directory_members"] == true {
		r.require()
	}
	var v []M
	if r.MessengerOnly {
		r.require()
		v = r.rows("SELECT id,name,avatar,role FROM users WHERE NOT banned AND listed AND directory AND NOT private_profile AND NOT EXISTS(SELECT FROM relations WHERE kind IN ('ignore','block') AND ((uid=users.id AND other=$3) OR (uid=$3 AND other=users.id))) AND norm(name) LIKE '%'||norm($1)||'%' ORDER BY name,id LIMIT 25 OFFSET $2", r.URL.Query().Get("q"), (page(r)-1)*24, r.uid)
	} else {
		v = leaders(r, 25, (page(r)-1)*24, r.URL.Query().Get("q"))
	}
	pagination(r, len(v) > 24)
	r.data["Items"] = v[:min(24, len(v))]
	r.render("members", r.tr("اعضای انجمن", "Members"))
}
func profile(r *request) {
	if r.MessengerOnly {
		r.require()
	}
	id := r.pathID()
	r.data["Profile"] = r.one("SELECT id,name,avatar,bio,website,signature,role,joined,activity_visible,allow_dm AND (NOT contacts_only OR EXISTS(SELECT FROM relations WHERE uid=$1 AND other=$3 AND kind='follow')) AND pass IS NOT NULL AS mailbox,coalesce((SELECT kind FROM relations WHERE uid=$3 AND other=$1),'') AS relation FROM users WHERE id=$1 AND NOT banned AND ((listed AND NOT private_profile AND (NOT profile_members OR $3>0) AND NOT EXISTS(SELECT FROM relations WHERE kind IN ('ignore','block') AND ((uid=$1 AND other=$3) OR (uid=$3 AND other=$1)))) OR $2 OR id=$3)", id, r.level == 2, r.uid)
	r.data["Track"] = r.library().Track(r.Context, id)
	r.wall(id)
	if !r.MessengerOnly && (id == r.uid || r.data["Profile"].(M)["activity_visible"] == true) {
		r.honours(id)
	}
	if r.MessengerOnly || (r.uid != id && r.data["Profile"].(M)["activity_visible"] != true) {
		r.render("profile", r.data["Profile"].(M)["name"].(string))
		return
	}
	r.fields(id, false)
	r.data["Achievements"] = r.one(`SELECT count(*) AS posts,count(*) FILTER(WHERE t.answer=p.id) AS solutions,count(*) FILTER(WHERE p.root) AS topics FROM posts p JOIN topics t ON t.id=p.tid JOIN categories c ON c.id=t.cid WHERE`+visible+"AND NOT p.hidden AND p.uid=$2", r.scope, id)
	r.data["Topics"] = r.rows("SELECT "+topicCols+joins+"WHERE"+visible+"AND t.uid=$2 ORDER BY t.active DESC LIMIT 12", r.scope, id)
	r.render("profile", r.data["Profile"].(M)["name"].(string))
}
func compose(r *request) {
	if r.uid == 0 {
		r.redirect("/login?next=/new")
		return
	}
	r.writable()
	if len(r.scope) == 0 {
		if r.admin {
			r.redirect("/admin?section=categories#add-category")
			return
		}
		fail(403, "هنوز انجمنی برای ارسال در دسترس شما نیست.", "No forums are available to you yet.")
	}
	r.data["CatID"] = num(r.URL.Query().Get("category"))
	r.render("compose", r.tr("شروع گفتگو", "Start a discussion"))
}
func thread(r *request) {
	id := r.pathID()
	t := r.one("SELECT "+topicCols+`,t.poll,(SELECT id FROM resources WHERE tid=t.id) AS resource,EXISTS(SELECT FROM bookmarks WHERE uid=$3 AND tid=t.id) AS saved,EXISTS(SELECT FROM watches WHERE uid=$3 AND tid=t.id) AS watching`+joins+"WHERE"+visible+"AND t.id=$2", r.scope, id, r.uid)
	r.data["Topic"] = t
	r.topicExtras(id)
	r.data["CatID"] = t["cid"]
	r.data["Index"] = r.public[t["cid"].(int64)]
	r.data["CanWrite"] = !r.kicked(id) && r.uid > 0 && (r.level == 2 || (!t["locked"].(bool) && !closed(t["closes"]) && r.openIDs[t["cid"].(int64)] && !r.data["Config"].(M)["readonly"].(bool)))
	order := "root DESC,p.created,p.id"
	if r.URL.Query().Get("sort") == "rating" && t["kind"] == "question" {
		order = "root DESC,p.score DESC,p.created,p.id"
		r.data["ByRating"] = true
	}
	list := r.rows(`SELECT p.id,p.uid,p.root,p.body,p.score,p.site_type,
 coalesce((SELECT reaction FROM likes WHERE uid=$2 AND pid=p.id),'') AS reaction,
 coalesce((SELECT weight FROM ratings WHERE uid=$2 AND pid=p.id),0) AS rating,
 EXISTS(SELECT FROM relations WHERE uid=$2 AND other=p.uid AND kind IN ('ignore','block')) AS ignored,
 u.signature,ARRAY(SELECT id FROM media WHERE pid=p.id ORDER BY id) AS media,(p.picture IS NOT NULL OR p.object_key IS NOT NULL) AS image,p.created,p.edited,u.name,u.role,u.avatar,(SELECT count(*) FROM likes WHERE pid=p.id) AS likes,EXISTS(SELECT FROM likes WHERE pid=p.id AND uid=$2) AS liked FROM posts p JOIN users u ON u.id=p.uid WHERE tid=$1 AND NOT p.hidden ORDER BY `+order+` LIMIT 26 OFFSET $3`, id, r.uid, (page(r)-1)*25)
	if len(list) == 0 {
		missing()
	}
	pagination(r, len(list) > 25)
	list = list[:min(len(list), 25)]
	r.data["Posts"] = list
	if r.uid != 0 {
		if r.has("reactions") {
			r.data["Reactions"] = r.rows(r.library().Query("reactions", "picker"))
		}
	}
	if r.has("resources") {
		r.resourceInfo(t)
	}
	if r.uid > 0 && r.Method == "GET" && r.data["ByRating"] == nil && r.Header.Get("Sec-GPC") != "1" {
		r.exec("INSERT INTO progress(uid,tid,pid) SELECT $1,$2,$3 FROM users WHERE id=$1 AND NOT quiet_reading ON CONFLICT(uid,tid) DO UPDATE SET pid=excluded.pid WHERE progress.pid<excluded.pid", r.uid, id, list[len(list)-1]["id"])
	}
	r.data["Desc"] = clip(list[0]["body"].(string), 155)
	if page(r) > 1 {
		r.data["Canonical"] = fmt.Sprintf("%s/t/%d?page=%d", r.Base, id, page(r))
	}
	if page(r) == 1 && r.public[t["cid"].(int64)] {
		r.data["Schema"] = schema(r, t, list)
	}
	if t["answer"] != nil {
		r.data["Solution"] = r.one("SELECT body,u.name FROM posts p JOIN users u ON u.id=p.uid WHERE p.id=$1 AND NOT p.hidden", t["answer"])
	}
	if r.library().Policy("related", "showRelated", map[string]string{"page": fmt.Sprint(page(r)), "tags": fmt.Sprint(len(t["tags"].([]any)))}, page(r) == 1 && len(t["tags"].([]any)) != 0) {
		r.data["Similar"] = r.rows(r.library().Query("related", "topics"), r.scope, id, r.library().Rule("related", "forum", 20))
	}
	if r.has("polls") && len(t["poll"].([]any)) > 0 {
		r.data["Options"] = r.rows(r.library().Query("polls", "results"), id, r.uid)
	}
	if r.Method == "GET" && page(r) == 1 {
		r.exec("INSERT INTO view_deltas(tid,lane,delta) VALUES($1,floor(random()*16)::int,1) ON CONFLICT(tid,lane) DO UPDATE SET delta=view_deltas.delta+1", id)
	}
	r.render("thread", t["title"].(string))
}
func picture(r *request) {
	b := r.one("SELECT picture,object_key FROM posts p JOIN topics t ON p.tid=t.id JOIN categories c ON c.id=t.cid WHERE (("+visible+" AND NOT p.hidden) OR ($3 AND p.pending)) AND (picture IS NOT NULL OR object_key IS NOT NULL) AND p.id=$2", r.scope, r.pathID(), r.level == 2)
	if b["picture"] == nil {
		guard(r.library().CloudImage(r.w, r.Request, b))
		return
	}
	r.w.Header().Set("Content-Type", "image/jpeg")
	r.w.Write(b["picture"].([]byte))
}
func history(r *request) {
	id := r.pathID()
	r.require()
	p := r.one("SELECT p.uid,p.tid FROM posts p JOIN topics t ON t.id=p.tid JOIN categories c ON c.id=t.cid WHERE"+visible+"AND NOT p.hidden AND p.id=$2", r.scope, id)
	if p["uid"] != r.uid {
		r.staff()
	}
	r.data["Items"] = r.rows("SELECT b.body,b.at,u.name FROM revisions b JOIN users u ON u.id=b.uid WHERE pid=$1 ORDER BY b.id DESC", id)
	r.render("history", r.tr("تاریخچهٔ ویرایش", "Edit history"))
}

// permalinks locate replies even after pagination changes during moderation.
func permalink(r *request) {
	id := r.pathID()
	p := r.one(`SELECT t.id, (SELECT count(*) FROM posts q WHERE q.tid=p.tid AND NOT q.hidden AND
  (q.root AND NOT p.root OR (q.root=p.root AND (q.created,q.id)<(p.created,p.id)))) AS before
 FROM posts p JOIN topics t ON t.id=p.tid JOIN categories c ON c.id=t.cid WHERE`+visible+"AND NOT p.hidden AND p.id=$2", r.scope, id)
	r.redirect(fmt.Sprintf("/t/%d?page=%d#p%d", p["id"], 1+p["before"].(int64)/25, id))
}
