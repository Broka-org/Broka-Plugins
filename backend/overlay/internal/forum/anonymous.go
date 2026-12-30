package forum

import "net/url"

func anonymous(r *request) {
	if !r.feature("incognito") {
		missing()
	}
	r.require()
	token := r.URL.Query().Get("link")
	if r.Method == "POST" {
		r.writable()
		r.limit("anonymous", 8)
		id := num(r.PostFormValue("id"))
		dest := "/anonymous"
		r.tx(func() {
			switch r.PostFormValue("action") {
			case "generate":
				r.exec("INSERT INTO incognito_links VALUES($1,$2) ON CONFLICT(owner_id) DO UPDATE SET token=$2", r.uid, random())
			case "disable":
				r.exec("DELETE FROM incognito_links WHERE owner_id=$1", r.uid)
			case "send":
				body := r.val("body", 1, 4000)
				r.filterText(body)
				if token != "" {
					uid := r.id("SELECT owner_id FROM incognito_links WHERE token=$1 AND owner_id<>$2 AND NOT blocked_pair(owner_id,$2) AND NOT EXISTS(SELECT FROM incognito_blocks WHERE owner_id=incognito_links.owner_id AND blocked=$2) FOR SHARE", token, r.uid)
					r.exec("INSERT INTO incognito_notes(author,recipient,body) VALUES($1,$2,$3)", r.uid, uid, body)
				} else {
					t := r.getTopic(id)
					r.open(t)
					r.id("SELECT tid FROM topic_options WHERE tid=$1 AND anonymous FOR SHARE", id)
					r.exec("INSERT INTO incognito_notes(author,tid,body) VALUES($1,$2,$3)", r.uid, id, body)
					dest = link(id)
				}
			case "block":
				r.exec("INSERT INTO incognito_blocks SELECT $1,author FROM incognito_notes WHERE recipient=$1 AND id=$2 AND NOT EXISTS(SELECT FROM users WHERE id=author AND role='admin') ON CONFLICT DO NOTHING", r.uid, id)
			case "delete":
				r.exec("DELETE FROM incognito_notes WHERE id=$1 AND (recipient=$2 OR author=$2 OR tid IS NOT NULL AND $3)", id, r.uid, r.level == 2)
			default:
				invalid()
			}
		})
		r.redirect(dest)
		return
	}
	if token != "" {
		r.id("SELECT owner_id FROM incognito_links WHERE token=$1", token)
		r.data["LinkToken"] = url.QueryEscape(token)
	} else {
		for _, v := range r.rows("SELECT token FROM incognito_links WHERE owner_id=$1", r.uid) {
			r.data["Invite"] = r.Base + "/anonymous?link=" + v["token"].(string)
		}
		r.data["AnonNotes"] = r.rows("SELECT id,body,created FROM incognito_notes WHERE recipient=$1 ORDER BY id DESC LIMIT 100", r.uid)
	}
	r.w.Header().Set("Referrer-Policy", "no-referrer")
	r.render("anonymous", r.tr("صندوق ناشناس", "Anonymous inbox"))
}
