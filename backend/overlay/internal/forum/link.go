package forum

import (
	"broka/internal/exchange"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// Only browser navigation crosses origins. Do not copy credentials, message
// text, tokens or arbitrary query strings to the Messenger origin.
func (r *request) messengerOrigin() *url.URL {
	base := strings.TrimRight(os.Getenv("BROKA_MESSENGER_URL"), "/")
	u, e := url.Parse(base)
	if e != nil || !exchange.SafeURL(base) || u.Path != "" || base == r.Base || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil
	}
	return u
}
func messengerLink(r *request) {
	r.requirePackage("messenger")
	u := r.messengerOrigin()
	if u == nil {
		missing()
	}
	u.Path = r.URL.Path
	if u.Path == "/messages" {
		if id := num(r.URL.Query().Get("to")); id > 0 {
			u.RawQuery = "to=" + url.QueryEscape(r.URL.Query().Get("to"))
		}
	}
	r.w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(r.w, r.Request, u.String(), 303)
}
