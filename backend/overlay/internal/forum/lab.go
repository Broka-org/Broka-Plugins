package forum

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

func (r *request) transferSelection(ids []int64) {
	code := strings.TrimSpace(r.PostFormValue("pair"))
	if r.data["LabSync"] != true || len(code) != 64 {
		denied()
	}
	var content strings.Builder
	count := 0
	for _, row := range r.samples() {
		if slices.Contains(ids, row["id"].(int64)) {
			count++
			content.WriteString(row["body"].(string) + "\n")
		}
	}
	if count != len(ids) || content.Len() > 60000 {
		invalid()
	}
	raw, _ := json.Marshal(map[string]string{"code": code, "text": content.String()})
	ctx, cancel := context.WithTimeout(r.Context, 8*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(r.data["LabURL"].(string), "/")+"/sync/v1/selection", bytes.NewReader(raw))
	if e != nil {
		invalid()
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("BROKA_LAB_SYNC_KEY"))
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e == nil {
		defer res.Body.Close()
		if res.StatusCode == 204 {
			return
		}
	}
	fail(502, "انتقال انجام نشد. کد و اتصال آزمایشگاه را بررسی کنید.", "Check your Lab connection and one-use code.")
}
