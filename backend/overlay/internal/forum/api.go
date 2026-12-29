package forum

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

func writeJSON(r *request, v any) {
	r.w.Header().Set("Content-Type", "application/json; charset=utf-8")
	check(json.NewEncoder(r.w).Encode(v))
}
func apiTopics(r *request) {
	writeJSON(r, M{"topics": topicList(r), "page": page(r), "more": r.data["Next"] != nil})
}
func apiThread(r *request) {
	id := r.pathID()
	t := r.one("SELECT "+topicCols+joins+"WHERE"+visible+"AND t.id=$2", r.scope, id)
	size := r.library().Rule("api", "pageSize", 100)
	posts := r.rows(r.library().Query("api", "posts"), id, (page(r)-1)*int64(size), size)
	writeJSON(r, M{"topic": t, "posts": posts, "page": page(r)})
}
func botPost(r *request) {

	var d draft
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil || dec.Decode(&struct{}{}) != io.EOF {
		invalid()
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(key) < 8 || len(key) > 160 {
		invalid()
	}
	id := int64(0)
	if r.PathValue("id") != "" {
		id = r.pathID()
	}
	r.botPublish("api:"+key, id, d)
}
func (r *request) botPublish(key string, id int64, d draft) {
	r.writable()
	r.limit("bot", r.library().Rule("api", "writes", 40))
	var tid int64
	r.tx(func() {
		if r.exec("INSERT INTO bot_requests(uid,key) VALUES($1,$2) ON CONFLICT DO NOTHING", r.uid, key) == 0 {
			tid = r.id("SELECT tid FROM bot_requests WHERE uid=$1 AND key=$2", r.uid, key)
			return
		}
		tid = r.publish(id, d)
		r.exec("UPDATE bot_requests SET tid=$3 WHERE uid=$1 AND key=$2", r.uid, key, tid)
	})
	writeJSON(r, M{"pending": r.data["Pending"] == true, "id": tid, "url": r.Base + link(tid)})
}
func preview(r *request) {
	r.require()
	s := r.val("body", 0, 50000)
	writeJSON(r, M{"html": markdown(s)})
}
func schema(r *request, t M, posts []M) M {
	p := posts[0]
	person := func(p M) M {
		return M{"@type": "Person", "name": p["name"], "url": fmt.Sprintf("%s/u/%d", r.Base, p["uid"])}
	}
	v := M{"@context": "https://schema.org", "@type": "DiscussionForumPosting", "url": r.Base + link(t["id"].(int64)), "headline": t["title"], "datePublished": p["created"], "dateModified": t["active"], "text": p["body"], "author": person(p), "commentCount": t["replies"]}
	if t["kind"] == "article" {
		v["@type"] = "Article"
		v["articleBody"] = p["body"]
	}
	if t["kind"] == "question" && len(posts) > 1 {
		q := M{"@type": "Question", "name": t["title"], "text": p["body"], "author": person(p), "datePublished": p["created"], "answerCount": t["replies"]}
		suggestions := []M{}
		add := func(a M) {
			answer := M{"@type": "Answer", "url": fmt.Sprintf("%s/p/%d", r.Base, a["id"]), "author": person(a), "datePublished": a["created"], "text": a["body"]}
			if t["answer"] == a["id"] {
				q["acceptedAnswer"] = answer
			} else {
				suggestions = append(suggestions, answer)
			}
		}
		for _, a := range posts[1:] {
			add(a)
		}
		if t["answer"] != nil && q["acceptedAnswer"] == nil {
			for _, a := range r.rows("SELECT p.id,p.uid,p.created,p.body,u.name FROM posts p JOIN users u ON u.id=p.uid WHERE p.id=$1 AND p.tid=$2 AND NOT p.hidden", t["answer"], t["id"]) {
				add(a)
			}
		}
		if len(suggestions) > 0 {
			q["suggestedAnswer"] = suggestions
		}
		return M{"@context": "https://schema.org", "@type": "QAPage", "mainEntity": q, "url": v["url"]}
	}
	comments := []M{}
	for _, a := range posts[1:] {
		comments = append(comments, M{"@type": "Comment", "text": a["body"], "author": person(a), "datePublished": a["created"]})
	}
	v["comment"] = comments
	return v
}
func robots(r *request) {
	r.w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(r.w, "User-agent: *\nAllow: /\nDisallow: /admin\nDisallow: /api/\nDisallow: /messages\nDisallow: /account\nSitemap: %s/sitemap.xml\n", r.Base)
	if r.BlogURL == r.Base+"/blog" {
		fmt.Fprintf(r.w, "Sitemap: %s/sitemap.xml\n", r.BlogURL)
	}
}
func sitemap(r *request) {
	r.w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	const size = 20000
	chunk := num(r.URL.Query().Get("part"))
	var b strings.Builder
	b.WriteString(xml.Header)
	if chunk == 0 {
		b.WriteString(`<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
		total := r.id("SELECT coalesce(max(id),1) FROM topics")
		for i := int64(1); i <= 1+(total-1)/size; i++ {
			fmt.Fprintf(&b, "<sitemap><loc>%s/sitemap.xml?part=%d</loc></sitemap>", r.Base, i)
		}
		b.WriteString("</sitemapindex>")
	} else {
		if chunk > 100000000 {
			missing()
		}
		b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
		if chunk == 1 {
			fmt.Fprintf(&b, "<url><loc>%s/</loc></url>", r.Base)
			for _, c := range r.rows("SELECT id FROM public_categories") {
				fmt.Fprintf(&b, "<url><loc>%s/?category=%d</loc></url>", r.Base, c["id"])
			}
		}
		for _, t := range r.rows("SELECT t.id,t.active FROM topics t JOIN categories c ON c.id=t.cid WHERE c.id IN(SELECT id FROM public_categories) AND NOT t.hidden AND t.id BETWEEN $1 AND $2 ORDER BY t.id", (chunk-1)*size+1, chunk*size) {
			fmt.Fprintf(&b, "<url><loc>%s/t/%d</loc><lastmod>%s</lastmod></url>", r.Base, t["id"], t["active"].(time.Time).Format(time.RFC3339))
		}
		b.WriteString("</urlset>")
	}
	io.WriteString(r.w, b.String())
}
func rss(r *request) {
	type item struct {
		Title string `xml:"title"`
		Link  string `xml:"link"`
		Date  string `xml:"pubDate"`
	}
	v := struct {
		XMLName xml.Name `xml:"rss"`
		Version string   `xml:"version,attr"`
		Title   string   `xml:"channel>title"`
		Link    string   `xml:"channel>link"`
		Desc    string   `xml:"channel>description"`
		Items   []item   `xml:"channel>item"`
	}{Version: "2.0", Title: r.data["Site"].(string), Link: r.Base, Desc: r.tr(r.data["Config"].(M)["intro_fa"].(string), r.data["Config"].(M)["intro_en"].(string))}
	for _, t := range r.rows("SELECT t.id,title,t.created FROM topics t JOIN categories c ON c.id=t.cid WHERE c.id IN(SELECT id FROM public_categories) AND NOT hidden ORDER BY t.created DESC LIMIT $1", r.library().Rule("syndication", "limit", 100)) {
		v.Items = append(v.Items, item{t["title"].(string), r.Base + link(t["id"].(int64)), t["created"].(time.Time).Format(time.RFC1123Z)})
	}
	r.w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	check(xml.NewEncoder(r.w).Encode(v))
}
func legacy(r *request) {
	id := r.id("SELECT t.id FROM legacy l JOIN topics t ON t.id=l.new_id JOIN categories c ON c.id=t.cid WHERE"+visible+"AND l.source=$2 AND l.kind='topic' AND l.old_id=$3", r.scope, r.PathValue("source"), r.pathID())
	http.Redirect(r.w, r.Request, link(id), 301)
}
