package forum

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"broka/internal/brokaai"
	"broka/internal/library"
)

func studioGate(r *request) {
	r.w.Header().Set("Cache-Control", "private, no-store")
	if !r.feature("ai-studio") || r.bot || r.MessengerOnly {
		missing()
	}
}
func aiStudio(r *request) {
	studioGate(r)
	r.require()
	r.render("ai-studio", r.tr("استودیوی بروکا", "Broka AI"))
}
func ids(r *request, key string) []int64 {
	out := []int64{}
	for _, v := range strings.Split(r.URL.Query().Get(key), ",") {
		if id := num(v); id != 0 {
			out = append(out, id)
		}
		if len(out) > 100 {
			invalid()
		}
	}
	return out
}

const visibleIdentity = ` AND NOT u.banned AND (u.id=$1 OR (u.listed AND NOT u.private_profile AND (NOT u.profile_members OR $1>0) AND NOT blocked_pair(u.id,$1))) `

func aiContext(r *request) {
	studioGate(r)
	enabled := map[string]bool{}
	installed := map[string]bool{}
	d := M{"available": enabled, "tools": installed}
	for _, f := range brokaai.Features {
		installed[f] = r.feature("ai-" + f)
	}
	if r.uid > 0 {
		if x := r.rows("SELECT endpoint,audio<>'' speech,array_to_string(disabled,',') disabled FROM ai_service WHERE enabled"); len(x) > 0 && brokaai.Unlocked() {
			d["endpoint"] = x[0]["endpoint"]
			for f, ok := range installed {
				enabled[f] = ok && !slices.Contains(strings.Split(x[0]["disabled"].(string), ","), f) && (f != "speech" || x[0]["speech"] == true)
			}
		}
		if x := r.rows(`SELECT consent,accepted,portrait,mood,presence,reactions,ink,default_font,introduction,tags,handwriting IS NOT NULL hasfont FROM ai_person WHERE uid=$1`, r.uid); len(x) > 0 {
			me := x[0]
			if me["accepted"] != d["endpoint"] {
				me["consent"] = []string{}
			}
			delete(me, "accepted")
			d["me"] = me
		}
	}
	if installed["brand"] {
		if x := r.rows("SELECT design,seasonal FROM ai_brand"); len(x) > 0 {
			d["brand"] = x[0]
		}
	}
	if installed["avatar"] || installed["ink"] || installed["profile"] {
		people := r.rows(`SELECT u.id,a.portrait,a.mood,a.ink AND a.handwriting IS NOT NULL ink,a.reactions,
 CASE WHEN a.presence='sleep' THEN 'sleep' WHEN a.presence='auto' AND u.activity_visible THEN
 CASE WHEN EXISTS(SELECT FROM sessions WHERE uid=u.id AND expires>now() AND seen>now()-interval '5 minutes') THEN 'online' ELSE 'away' END ELSE 'hidden' END presence,
 CASE WHEN u.activity_visible OR u.id=$1 THEN a.introduction ELSE '' END introduction,
 CASE WHEN u.activity_visible OR u.id=$1 THEN a.tags ELSE '' END tags
 FROM ai_person a JOIN users u ON a.uid=u.id WHERE a.uid=ANY($2) `+visibleIdentity, r.uid, ids(r, "ids"))
		for _, x := range people {
			if !installed["avatar"] {
				delete(x, "portrait")
				delete(x, "mood")
				delete(x, "presence")
			}
			if !installed["profile"] {
				delete(x, "introduction")
				delete(x, "tags")
			}
			if !installed["ink"] {
				delete(x, "ink")
			}
			if !installed["emoji"] {
				delete(x, "reactions")
			}
		}
		d["people"] = people
	}
	if installed["emoji"] && installed["avatar"] {
		// Only explicitly opted-in characters appear. Do not return voter IDs.
		d["votes"] = r.rows(`WITH eligible AS (
 SELECT 'p' || p.id ref,l.uid,l.reaction code FROM posts p JOIN topics t ON p.tid=t.id JOIN likes l ON l.pid=p.id WHERE p.id=ANY($2) AND NOT p.hidden AND NOT p.pending AND NOT t.hidden AND t.cid=ANY($4) AND NOT blocked_pair(p.uid,$1) AND NOT blocked_pair(t.uid,$1)
 UNION ALL SELECT 's' || s.id,z.uid,z.emoji FROM social s JOIN social_reactions z ON s.id=z.entry WHERE s.id=ANY($3) AND social_visible(s,$1,$4))
 SELECT ref,code,portrait FROM (SELECT e.*,a.portrait,row_number() OVER(PARTITION BY ref ORDER BY e.uid) n FROM eligible e JOIN ai_person a ON a.uid=e.uid JOIN users u ON u.id=a.uid WHERE a.reactions AND a.portrait IS NOT NULL `+visibleIdentity+`) q WHERE n<=6`, r.uid, ids(r, "p"), ids(r, "s"), r.scope)
	}
	writeJSON(r, d)
}

var quotedLine = regexp.MustCompile(`(?m)^[\t ]*>`)
var colorCode = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func color(r *request, k string) string {
	s := r.val(k, 7, 7)
	if !colorCode.MatchString(s) {
		invalid()
	}
	return s
}
func object(x M) string { b, e := json.Marshal(x); check(e); return string(b) }
func aiSettings(r *request) {
	studioGate(r)
	r.require()
	op := r.val("op", 1, 16)
	r.tx(func() {
		if op == "erase" {
			r.exec("DELETE FROM ai_person WHERE uid=$1", r.uid)
			return
		}
		if op == "consent" {
			ep := r.val("endpoint", 0, 500)
			yes := []string{}
			for _, f := range brokaai.Features {
				if r.flag(f) && r.feature("ai-"+f) {
					yes = append(yes, f)
				}
			}
			if len(yes) > 0 {
				r.one("SELECT 1 FROM ai_service WHERE enabled AND endpoint=$1 FOR SHARE", ep)
			}
			r.exec(`INSERT INTO ai_person(uid,accepted,consent,default_font) VALUES($1,$2,$3,$4)
 ON CONFLICT(uid) DO UPDATE SET accepted=$2,consent=$3,default_font=$4`, r.uid, ep, yes, r.flag("default"))
			return
		}
		if !slices.Contains(brokaai.Features, op) || !r.feature("ai-"+op) {
			missing()
		}
		if !r.flag("clear") {
			r.writable()
			if r.data["Review"] == true && !r.admin {
				denied()
			}
		}
		if op == "brand" {
			if !r.primary() {
				denied()
			}
			if r.flag("clear") {
				r.exec("DELETE FROM ai_brand")
			} else {
				design := object(M{"glyph": r.val("glyph", 1, 3), "primary": color(r, "primary"), "accent": color(r, "accent"), "shape": allowed(r.PostFormValue("shape"), []string{"petal", "tile", "orbit"})})
				r.exec("INSERT INTO ai_brand(design,seasonal) VALUES($1,$2) ON CONFLICT(singleton) DO UPDATE SET design=$1,seasonal=$2", design, r.flag("seasonal"))
			}
			r.audit("ai-brand", 0)
			return
		}
		r.exec("INSERT INTO ai_person(uid) VALUES($1) ON CONFLICT DO NOTHING", r.uid)
		switch op {
		case "profile":
			bio, tags := "", ""
			if !r.flag("clear") {
				bio, tags = r.val("bio", 1, 500), r.val("tags", 0, 150)
			}
			r.exec("UPDATE ai_person SET introduction=$2,tags=$3 WHERE uid=$1", r.uid, bio, tags)
		case "avatar":
			if r.flag("clear") {
				r.exec("UPDATE ai_person SET portrait=NULL,presence='hidden',mood='calm',reactions=false WHERE uid=$1", r.uid)
				return
			}
			portrait := object(M{"skin": color(r, "skin"), "hair": color(r, "hair"), "iris": color(r, "iris"), "accent": color(r, "accent"), "style": allowed(r.PostFormValue("style"), []string{"wave", "short", "long", "none"}), "glasses": r.flag("glasses")})
			mood := allowed(r.PostFormValue("mood"), []string{"calm", "happy", "sad", "wow", "love", "angry", "laugh"})
			presence := allowed(r.PostFormValue("presence"), []string{"hidden", "auto", "sleep"})
			r.exec("UPDATE ai_person SET portrait=$2,mood=$3,presence=$4,reactions=$5 WHERE uid=$1", r.uid, portrait, mood, presence, r.flag("reactions") && r.feature("ai-emoji"))
		case "ink":
			if r.flag("clear") {
				r.exec("UPDATE ai_person SET handwriting=NULL,ink=false WHERE uid=$1", r.uid)
				return
			}
			strokes := r.val("font", 0, 400000)
			if strokes != "" {
				validateInk([]byte(strokes))
				r.exec("UPDATE ai_person SET handwriting=$2 WHERE uid=$1", r.uid, []byte(strokes))
			}
			r.exec("UPDATE ai_person SET ink=$2 WHERE uid=$1", r.uid, r.flag("ink"))
		default:
			invalid()
		}
	})
	writeJSON(r, M{"ok": true})
}

func (r *request) publicIDs() []int64 {
	list := []int64{}
	for _, id := range r.scope {
		if r.public[id] {
			list = append(list, id)
		}
	}
	return list
}
func (r *request) audioAsset(id int64, endpoint string) ([]byte, string) {
	x := r.one(`SELECT a.mime,a.bytes,a.content,a.object_key FROM assets a JOIN ai_person m ON m.uid=a.uid JOIN users u ON u.id=a.uid
 WHERE a.id=$1 AND NOT a.hidden AND NOT u.banned AND a.bytes BETWEEN 1 AND 20971520
 AND m.accepted=$4 AND 'speech'=ANY(m.consent) AND NOT blocked_pair(a.uid,$2)
 AND (a.uid=$2 OR (u.listed AND NOT u.private_profile AND NOT u.profile_members AND (
 EXISTS(SELECT FROM social s WHERE s.asset=a.id AND s.uid=a.uid AND cardinality(s.except_ids)=0 AND social_visible(s,$2,$3) AND social_visible(s,0,$3))
 OR EXISTS (SELECT FROM topic_assets z JOIN posts p ON p.id=z.pid JOIN topics t ON t.id=p.tid WHERE z.asset=a.id AND p.uid=a.uid AND t.cid=ANY($3) AND NOT t.hidden AND NOT p.hidden AND NOT p.pending AND NOT blocked_pair(t.uid,$2)))))`, id, r.uid, r.publicIDs(), endpoint)
	b, _ := x["content"].([]byte)
	if k, ok := x["object_key"].(string); ok {
		res, e := library.Storage().GetAsset(r.Context, k, "")
		if e != nil {
			missing()
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			missing()
		}
		b, e = io.ReadAll(io.LimitReader(res.Body, 20<<20+1))
		if e != nil {
			missing()
		}
	}
	if int64(len(b)) != x["bytes"] {
		invalid()
	}
	return b, x["mime"].(string)
}
func readUpload(r *request, n int64) []byte {
	f, _, e := r.FormFile("file")
	if e != nil {
		invalid()
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, n+1))
	if e != nil || len(b) == 0 || int64(len(b)) > n {
		invalid()
	}
	return b
}

// Bound expensive decoding before provider admission. The HTTP wrapper
// separately limits multipart memory and disk usage.
var mediaSlots = make(chan struct{}, 4)

func aiRun(r *request) {
	studioGate(r)
	r.writable()
	feature := allowed(r.val("feature", 1, 14), brokaai.Features)
	if !r.feature("ai-"+feature) || !r.flag("send") || feature == "brand" && !r.primary() || feature == "badges" && !r.admin {
		denied()
	}
	ep := r.val("endpoint", 1, 500)
	if len(r.rows("SELECT FROM ai_person WHERE uid=$1 AND accepted=$2 AND $3=ANY(consent)", r.uid, ep, feature)) == 0 {
		denied()
	}
	if len(r.rows("SELECT FROM ai_service WHERE enabled AND endpoint=$1 AND NOT ($2=ANY(disabled))", ep, feature)) == 0 {
		fail(503, "این ابزار فعال نیست.", "Tool disabled.")
	}
	r.limit("ai", 12)
	if feature == "ink" || feature == "speech" || feature == "avatar" {
		select {
		case mediaSlots <- struct{}{}:
			defer func() { <-mediaSlots }()
		default:
			fail(429, "اندکی صبر کنید.", "Media processing at capacity.")
		}
	}
	req := brokaai.Request{Feature: feature}
	result := M{}
	switch feature {
	case "ink", "avatar":
		raw := readUpload(r, 3<<20)
		cfg, e := jpeg.DecodeConfig(bytes.NewReader(raw))
		if e != nil || cfg.Width > 2048 || cfg.Height > 2048 {
			invalid()
		}
		img, e := jpeg.Decode(bytes.NewReader(raw))
		if e != nil {
			invalid()
		}
		var b bytes.Buffer
		check(jpeg.Encode(&b, img, &jpeg.Options{Quality: 86}))
		req.Image = b.Bytes()
		req.Text = "Analyse the supplied image for this design."
		if feature == "avatar" {
			req.Instruction = `Describe the drawn character to match the photo, without identifying anybody. Only return JSON with skin,hair,iris,accent (#RRGGBB), glasses (boolean), style (wave|short|long|none).`
		} else {
			req.Instruction = `Analyse handwriting and paper contrast. Only return JSON with threshold (integer 50-240 for dark strokes on white), slant (degrees of correction -15 to 15) and a short tip in the requested language.`
		}
	case "proof":
		req.Text = r.val("text", 1, 12000)
		req.Instruction = "List concise spelling, punctuation and grammar issues and suggestions, including Persian half-spaces where relevant. Reply in the text language. Do not rewrite the entire draft."
	case "emoji":
		req.Text = r.val("text", 1, 5000)
		req.Instruction = "Return only JSON with mood (one of calm,happy,sad,wow,love,angry,laugh) and emoji (one Unicode emoji) that fit the text."
	case "brand":
		req.Text = r.val("text", 1, 700)
		req.Instruction = "Design an expressive high-contrast monogram. Only return JSON with glyph (1-3 characters), primary and accent (#RRGGBB), shape (tile|orbit|petal)."
	case "badges":
		req.Text = r.val("text", 1, 500)
		req.Instruction = "Design a recognition badge. Only return JSON with label (under 80 characters), detail (under 280), symbol (one Unicode emoji), color (jade|amber|indigo|rose|sky). Preserve {year} if given."
	case "speech":
		typ := ""
		if id := num(r.PostFormValue("asset")); id != 0 {
			req.Audio, typ = r.audioAsset(id, ep)
		} else {
			req.Audio = readUpload(r, 20<<20)
			typ = http.DetectContentType(req.Audio)
		}
		ext := map[string]string{"audio/wave": "wav", "audio/wav": "wav", "audio/mpeg": "mp3", "audio/ogg": "ogg", "application/ogg": "ogg", "audio/webm": "webm", "video/webm": "webm", "video/mp4": "mp4", "audio/mp4": "m4a", "audio/flac": "flac"}[typ]
		if ext == "" {
			invalid()
		}
		req.Filename = "clip." + ext
	case "summary", "profile":
		var rows []M
		if feature == "summary" {
			tid := num(r.PostFormValue("tid"))
			r.one("SELECT id FROM topics WHERE id=$1 AND cid=ANY($2) AND NOT hidden AND NOT blocked_pair(uid,$3)", tid, r.publicIDs(), r.uid)
			rows = r.rows(`SELECT p.id,left(p.body,3200) body,length(p.body)>3200 shortened FROM posts p JOIN ai_person a ON p.uid=a.uid JOIN users u ON u.id=p.uid
 WHERE p.tid=$1 AND NOT p.hidden AND NOT p.pending AND NOT u.banned AND NOT blocked_pair(p.uid,$2)
 AND u.listed AND u.activity_visible AND NOT u.private_profile AND NOT u.profile_members AND a.accepted=$3 AND 'summary'=ANY(a.consent)
 AND ($4::bigint=0 OR p.id<$4) AND p.body !~ '(?n)^[[:blank:]]*>' AND position('[quote' in lower(p.body))=0
 ORDER BY p.id DESC LIMIT 41`, tid, r.uid, ep, num(r.PostFormValue("before")))
			req.Instruction = "Summarize only these excerpts, ordered newest first. Cite post IDs. Separate agreements, disagreements, unresolved questions and conclusions. Never imply consensus or complete coverage."
		} else {
			rows = r.rows(`SELECT * FROM (SELECT left(p.body,1200) body,p.created FROM posts p JOIN topics t ON t.id=p.tid WHERE p.uid=$1 AND t.cid=ANY($2) AND NOT t.hidden AND NOT p.hidden AND NOT p.pending AND NOT blocked_pair(t.uid,$1)
 UNION ALL SELECT left(s.body,1200),s.created FROM social s WHERE s.uid=$1 AND s.wall=$1 AND NOT s.story AND s.body<>'' AND cardinality(s.except_ids)=0 AND social_visible(s,0,$2)) own ORDER BY created DESC LIMIT 28`, r.uid, r.publicIDs())
			req.Instruction = "Draft a short first-person introduction based only on interests and communication style evident in the excerpts. Never infer sensitive traits, mental health or demographics. Return only JSON with bio (under 450 characters) and tags (a comma separated string under 140 characters)."
		}
		var b strings.Builder
		used := 0
		for _, row := range rows {
			body := row["body"].(string)
			if strings.Contains(strings.ToLower(body), "[quote") || quotedLine.MatchString(body) {
				continue
			}
			record := M{"text": body}
			if feature == "summary" {
				record["id"] = row["id"]
				if used == 40 {
					result["more"] = true
					break
				}
				if row["shortened"] == true {
					record["truncated"] = true
				}
			}
			line := object(record)
			if b.Len()+len(line)+1 > 48000 {
				if feature == "summary" {
					result["more"] = true
				}
				break
			}
			if feature == "summary" {
				result["before"] = fmt.Sprint(row["id"])
				if row["shortened"] == true {
					result["shortened"] = true
				}
			}
			fmt.Fprintln(&b, line)
			used++
		}
		if used == 0 {
			fail(422, "نوشتهٔ عمومی دارای رضایت یافت نشد.", "No eligible public posts.")
		}
		result["included"] = used
		req.Text = b.String()
	}
	req.Instruction += " Output language: " + r.tr("Persian", "English") + "."
	out, e := brokaai.Infer(r.Context, r.DB, r.uid, ep, req)
	if e == brokaai.ErrBusy {
		fail(429, "سهمیه یا ظرفیت کافی نیست.", "Capacity or quota exceeded.")
	}
	if e != nil {
		fail(503, "سرویس فعلاً در دسترس نیست.", "AI tool unavailable.")
	}
	result["text"] = out
	writeJSON(r, result)
}
func aiFont(r *request) {
	studioGate(r)
	if !r.feature("ai-ink") {
		missing()
	}
	x := r.one(`SELECT a.handwriting FROM ai_person a JOIN users u ON a.uid=u.id WHERE a.uid=$2 AND (a.ink OR a.uid=$1) AND a.handwriting IS NOT NULL `+visibleIdentity, r.uid, r.pathID())
	b := x["handwriting"].([]byte)
	if r.URL.Query().Get("source") == "1" && r.uid == r.pathID() {
		r.w.Header().Set("Content-Type", "application/json")
		r.w.Write(b)
		return
	}
	r.limit("ink-render", 180)
	r.w.Header().Set("Content-Type", "font/ttf")
	if r.URL.Query().Get("download") == "1" {
		r.w.Header().Set("Content-Disposition", "attachment; filename=Broka-"+strconv.FormatInt(r.pathID(), 10)+".ttf")
	}
	r.w.Write(inkFont(b))
}
