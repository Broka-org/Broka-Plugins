package forum

import (
	"sync"
	"time"
)

type summary struct {
	mu                      sync.Mutex
	revision                int64
	until                   time.Time
	tags, trending, leaders []M
}

func (r *request) loadScope() {
	r.openIDs = map[int64]bool{}
	r.public = map[int64]bool{}
	r.scope = []int64{}
	cats := r.rows("SELECT c.*,s.writable,s.public,s.depth FROM category_scope($1,$2) s JOIN categories c ON c.id=s.cid ORDER BY s.ordering", r.uid, r.level)
	for _, c := range cats {
		id := c["id"].(int64)
		r.scope = append(r.scope, id)
		r.openIDs[id] = c["writable"].(bool)
		r.public[id] = c["public"].(bool)
		c["archived"] = !r.openIDs[id]
	}
	r.data["Cats"] = cats
}
func (r *request) summaries(feed bool) {
	// Only guest summaries can be shared. Private permissions and personalized
	// results never enter the cache. Revision participates in the same commit
	// as every change that could make a cached title or author private.
	if r.uid != 0 {
		r.loadTags()
		if feed {
			r.loadRail()
		}
		return
	}
	c := &r.App.publicSummary
	rev := r.data["Config"].(M)["revision"].(int64)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.revision != rev || time.Now().After(c.until) {
		r.loadTags()
		c.tags = r.data["Tags"].([]M)
		c.trending = nil
		c.leaders = nil
		c.revision = rev
		c.until = time.Now().Add(8 * time.Second)
	}
	r.data["Tags"] = c.tags
	if feed {
		if c.leaders == nil {
			r.loadRail()
			c.leaders = r.data["Leaders"].([]M)
			c.trending = r.data["Trending"].([]M)
		}
		r.data["Trending"] = c.trending
		r.data["Leaders"] = c.leaders
	}
}
func (r *request) loadTags() {
	r.data["Tags"] = r.rows(`SELECT tag,count(*) AS n FROM (SELECT tags FROM topics t JOIN categories c ON c.id=t.cid WHERE NOT t.hidden AND c.id=ANY($1::bigint[]) ORDER BY t.active DESC,t.id DESC LIMIT 500) hot CROSS JOIN unnest(hot.tags) tag GROUP BY tag ORDER BY n DESC,tag LIMIT 8`, r.scope)
}
func (r *request) loadRail() {
	r.data["Trending"] = r.rows("SELECT * FROM (SELECT "+topicCols+joins+"WHERE"+visible+"AND NOT t.pinned AND t.replies>0 ORDER BY t.active DESC,t.id DESC LIMIT 500) t ORDER BY (t.replies+ln(1+t.views::float8))/power(1+greatest(0,extract(epoch from (now()-t.active))::float8)/86400,0.65) DESC,t.id DESC LIMIT 4", r.scope)
	if r.uid == 0 && r.data["Config"].(M)["directory_members"] == true {
		r.data["Leaders"] = []M{}
		return
	}
	r.data["Leaders"] = r.rows(`WITH excluded AS MATERIALIZED (
 SELECT other AS id FROM relations WHERE uid=$2 AND kind IN ('ignore','block')
 UNION ALL SELECT uid FROM relations WHERE other=$2 AND kind IN ('ignore','block')),
 recent AS MATERIALIZED (
 SELECT p.id,p.uid,t.answer FROM posts p JOIN topics t ON t.id=p.tid JOIN categories c ON c.id=t.cid
 WHERE NOT p.hidden AND NOT p.pending AND NOT t.hidden AND t.uid NOT IN (SELECT id FROM excluded) AND c.id=ANY($1::bigint[]) ORDER BY p.id DESC LIMIT 1000),
 scores AS (SELECT p.uid,sum(1+CASE WHEN p.answer=p.id THEN 10 ELSE 0 END+(SELECT coalesce(sum(coalesce(v.points,1)),0) FROM likes l JOIN users u ON u.id=l.uid LEFT JOIN reaction_values v ON v.kind='topic' AND v.code=l.reaction WHERE l.pid=p.id AND l.uid<>p.uid AND NOT u.banned AND l.uid NOT IN (SELECT id FROM excluded)))::bigint AS score
 FROM recent p GROUP BY p.uid ORDER BY score DESC,p.uid LIMIT 25)
 SELECT u.id,u.name,u.avatar,s.score FROM scores s JOIN users u ON u.id=s.uid WHERE NOT banned AND u.listed AND u.directory AND NOT u.private_profile AND (NOT u.profile_members OR $2>0) AND u.id NOT IN (SELECT id FROM excluded) ORDER BY s.score DESC,u.id LIMIT 5`, r.scope, r.uid)
}
