package forum

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Telegram is an optional inbound command bridge for one trusted operator.
// Only explicit commands are copied to the forum.
type Telegram struct {
	Secret                 string
	Chat, Sender, Category int64
}

func telegram(r *request) {
	var update struct {
		ID      int64 `json:"update_id"`
		Message struct {
			Chat struct{ ID int64 }
			From struct {
				ID  int64
				Bot bool `json:"is_bot"`
			}
			Text string
		}
	}
	if json.NewDecoder(r.Body).Decode(&update) != nil {
		invalid()
	}
	m := update.Message
	cfg := r.Telegram
	if update.ID <= 0 || m.From.Bot || m.Chat.ID != cfg.Chat || m.From.ID != cfg.Sender {
		writeJSON(r, M{"ignored": true})
		return
	}
	cmd, args, _ := strings.Cut(strings.TrimSpace(m.Text), " ")
	d := draft{Category: cfg.Category}
	var id int64
	switch cmd {
	case r.library().Command("topic"):
		d.Title, d.Body, _ = strings.Cut(args, "\n")
	case r.library().Command("reply"):
		var raw string
		raw, d.Body, _ = strings.Cut(args, " ")
		id = num(raw)
		if id == 0 {
			invalid()
		}
	default:
		writeJSON(r, M{"ignored": true})
		return
	}
	r.botPublish(fmt.Sprintf("telegram:%d:%d", cfg.Chat, update.ID), id, d)
}
