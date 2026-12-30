package forum

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"os"

	"crypto/rand"
	"encoding/json"
	"fmt"
	"github.com/notnil/chess"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
)

type tableState struct {
	Phase, Prompt, Result, Fen string
	Turn                       int
	Round                      int
	Until                      int64
	Moves                      []string
	Drawn                      []int
	Dice                       []int
	Board                      [26]int
	Cards                      map[int64][]int
	Answers                    map[int64]string
	Roles                      map[int64]string
	Votes                      map[int64]int64
	Out                        []int64
	Pairs                      []int64
	Next                       []int64
	History                    []string
}

var titles = []string{"chess", "mafia", "truth", "cards", "names", "bingo", "backgammon", "bracket", "meet"}

func dice(n int) int {
	x, e := rand.Int(rand.Reader, big.NewInt(int64(n)))
	check(e)
	return int(x.Int64())
}
func pick(n, limit int) []int {
	pool := make([]int, limit)
	for i := range pool {
		pool[i] = i + 1
	}
	for i := range n {
		j := i + dice(limit-i)
		pool[i], pool[j] = pool[j], pool[i]
	}
	return pool[:n]
}
func (r *request) gameStaff() bool {
	return r.admin || r.id("SELECT count(*) FROM staff_rights WHERE uid=$1 AND permission='games'", r.uid) > 0
}
func (r *request) gameOn(game string) bool {
	if game == "meet" {
		return r.has("calls")
	}
	return slices.Contains(titles, game) && r.has("game-"+game)
}
func arena(r *request) {
	r.require()
	if !r.has("arena") {
		missing()
	}
	r.w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Method == "GET" && r.URL.Query().Get("data") != "1" {
		r.render("arena", r.tr("میدان بازی", "Game rooms"))
		return
	}
	code := r.Header.Get("X-Broka-Room")
	if code == "" {
		code = r.URL.Query().Get("room")
	}
	r.w.Header().Set("Cache-Control", "private, no-store")
	write := r.Method == "POST"
	op := r.PostFormValue("op")
	if write {
		r.writable()
	}
	staff := r.gameStaff()
	out := M{"relayed": os.Getenv("BROKA_TURN_URL") != "", "user": r.uid, "staff": staff, "csrf": r.csrf, "calls": r.has("calls")}
	if code == "" {
		if write {
			r.limit("newgames", 12)
			switch op {
			case "prompt":
				if !staff {
					denied()
				}
				r.exec("INSERT INTO arena_questions(kind,body,author) VALUES($1,$2,$3)", allowed(r.PostFormValue("kind"), []string{"truth", "dare", "names"}), r.val("prompt", 1, 360), r.uid)
			case "delete-prompt":
				if !staff {
					denied()
				}
				r.exec("DELETE FROM arena_questions WHERE id=$1", num(r.PostFormValue("id")))
			case "create":
				game := r.val("game", 2, 14)
				if !r.gameOn(game) || game == "bracket" && !staff {
					denied()
				}
				title := r.val("title", 1, 90)
				r.filterText(title)
				code = random()
				r.exec("INSERT INTO arena_tables(code,host,game,title,open,players) VALUES($1,$2,$3,$4,$5,ARRAY[$2::bigint])", code, r.uid, game, title, r.flag("public") && game != "meet")
				out["code"] = code
			default:
				invalid()
			}
		}
		var games []string
		for _, g := range titles {
			if r.gameOn(g) && (g != "bracket" || staff) {
				games = append(games, g)
			}
		}
		out["games"] = games
		out["tables"] = r.rows(`SELECT title,game,code,cardinality(players) seats FROM arena_tables WHERE (open OR $1=ANY(players)) AND NOT blocked_pair($1,host) AND updated>now()-interval '7 days' ORDER BY updated DESC LIMIT 50`, r.uid)
		if staff {
			out["prompts"] = r.rows("SELECT * FROM arena_questions ORDER BY id DESC LIMIT 100")
		}
		writeJSON(r, out)
		return
	}
	if len(code) != 43 {
		missing()
	}
	r.tx(func() {
		suffix := ""
		if write {
			suffix = " FOR UPDATE"
		}
		row := r.one("SELECT *,state::text raw,array_to_json(players)::text roster FROM arena_tables WHERE code=$1 AND updated>now()-interval '7 days' AND NOT blocked_pair($2,host)"+suffix, code, r.uid)
		game := row["game"].(string)
		if !r.gameOn(game) {
			missing()
		}
		var s tableState
		var players []int64
		check(json.Unmarshal([]byte(row["raw"].(string)), &s))
		check(json.Unmarshal([]byte(row["roster"].(string)), &players))
		me := slices.Index(players, r.uid)
		leader := row["host"] == r.uid
		if write {
			switch op {
			case "join":
				if me >= 0 || s.Phase != "" || len(players) >= 24 || game == "meet" && len(players) >= 8 || (game == "chess" || game == "backgammon") && len(players) >= 2 {
					denied()
				}
				if r.id("SELECT count(*) FROM unnest($1::bigint[]) person WHERE blocked_pair(person,$2)", players, r.uid) > 0 {
					denied()
				}
				players = append(players, r.uid)
				me = len(players) - 1
			case "end":
				if !leader {
					denied()
				}
				r.exec("DELETE FROM arena_tables WHERE code=$1", code)
				out["closed"] = true
				return
			case "leave":
				if leader || me < 0 || s.Phase != "" {
					denied()
				}
				players = slices.Delete(players, me, me+1)
				me = -1
				r.exec("DELETE FROM arena_presence WHERE code=$1 AND uid=$2", code, r.uid)
			case "presence", "signal", "hangup":
				if !r.has("calls") || me < 0 {
					denied()
				}
				if op == "hangup" {
					r.exec("DELETE FROM arena_signals WHERE code=$1 AND (sender=$2 OR recipient=$2)", code, r.uid)
					r.exec("DELETE FROM arena_presence WHERE code=$1 AND uid=$2", code, r.uid)
				} else if op == "presence" {
					if r.id("SELECT count(*) FROM arena_presence WHERE code=$1 AND uid<>$2 AND online>now()-interval '35 seconds'", code, r.uid) >= 8 {
						denied()
					}
					r.exec("INSERT INTO arena_presence(code,uid) VALUES($1,$2) ON CONFLICT(code,uid) DO UPDATE SET online=now()", code, r.uid)
					if uri, secret := os.Getenv("BROKA_TURN_URL"), os.Getenv("BROKA_TURN_SECRET"); uri != "" {
						if (!strings.HasPrefix(uri, "turn:") && !strings.HasPrefix(uri, "turns:")) || len(secret) < 32 {
							fail(503, "تنظیمات تماس نامعتبر است.", "Invalid relay configuration.")
						}
						// TURN REST API short-lived credentials for a site's own relay.
						user := fmt.Sprintf("%d:%d", time.Now().Add(time.Hour).Unix(), r.uid)
						mac := hmac.New(sha1.New, []byte(secret))
						mac.Write([]byte(user))
						out["relay"] = M{"urls": uri, "username": user, "credential": base64.StdEncoding.EncodeToString(mac.Sum(nil))}
					}
					r.exec("DELETE FROM arena_signals WHERE created<now()-interval '90 seconds'")
				} else {
					r.limit("signal", 60)
					peer := num(r.PostFormValue("peer"))
					if peer == r.uid || !slices.Contains(players, peer) || r.id("SELECT count(*) FROM arena_presence WHERE code=$1 AND uid IN ($2,$3) AND online>now()-interval '35 seconds'", code, r.uid, peer) != 2 {
						denied()
					}
					var offer struct {
						Type string `json:"type"`
						SDP  string `json:"sdp"`
					}
					data := r.val("body", 1, 32000)
					if json.Unmarshal([]byte(data), &offer) != nil || (offer.Type != "offer" && offer.Type != "answer") || !strings.HasPrefix(offer.SDP, "v=0") {
						invalid()
					}
					r.exec("INSERT INTO arena_signals(code,sender,recipient,body) VALUES($1,$2,$3,$4)", code, r.uid, peer, data)
				}
				out["ok"] = true
				return
			default:
				if me < 0 || num(r.PostFormValue("rev")) != row["revision"].(int64) {
					fail(409, "وضعیت بازی تغییر کرد.", "Room changed. Refresh.")
				}
				if op == "start" {
					if !leader || s.Phase != "" && s.Phase != "done" || len(players) < 2 || game == "meet" || game == "mafia" && len(players) < 4 {
						invalid()
					}
					if game == "bracket" && !staff {
						denied()
					}
					s = tableState{Phase: "play", Round: s.Round + 1, Cards: map[int64][]int{}, Answers: map[int64]string{}, Roles: map[int64]string{}, Votes: map[int64]int64{}}
					switch game {
					case "chess":
						s.Fen = chess.NewGame().FEN()
					case "names":
						s.Prompt = r.question("names")
						s.Until = time.Now().Unix() + 90
					case "mafia":
						s.Phase = "night"
						for _, v := range players {
							s.Roles[v] = "citizen"
						}
						for _, n := range pick(len(players)/4, len(players)) {
							s.Roles[players[n-1]] = "mafia"
						}
					case "bingo":
						for _, v := range players {
							s.Cards[v] = pick(15, 90)
							slices.Sort(s.Cards[v])
						}
					case "bracket":
						for _, n := range pick(len(players), len(players)) {
							s.Pairs = append(s.Pairs, players[n-1])
						}
					case "backgammon":
						for i, n := range map[int]int{24: 2, 13: 5, 8: 3, 6: 5} {
							s.Board[i] = n
							s.Board[25-i] = -n
						}
					}
				} else {
					if s.Phase == "" || s.Phase == "done" {
						invalid()
					}
					s.move(r, game, players, me, op)
				}
			}
			raw, e := json.Marshal(s)
			check(e)
			r.exec("UPDATE arena_tables SET players=$2,state=$3::jsonb,revision=revision+1,updated=now() WHERE code=$1", code, players, string(raw))
			row["revision"] = row["revision"].(int64) + 1
		}
		out["game"] = game
		out["host"] = leader
		out["title"] = row["title"]
		out["revision"] = row["revision"]
		out["seat"] = me
		out["players"] = r.rows(`SELECT id,name FROM users WHERE id=ANY($1::bigint[]) ORDER BY array_position($1::bigint[],id)`, players)
		if me >= 0 {
			out["card"] = s.Cards[r.uid]
			out["role"] = s.Roles[r.uid]
			if r.has("calls") {
				out["peers"] = r.rows("SELECT uid FROM arena_presence WHERE code=$1 AND online>now()-interval '35 seconds' AND uid<>$2", code, r.uid)
				out["signals"] = r.rows("SELECT id,sender,body FROM arena_signals WHERE code=$1 AND recipient=$2 AND id>$3 AND created>now()-interval '75 seconds' ORDER BY id LIMIT 16", code, r.uid, num(r.URL.Query().Get("cursor")))
			}
		}
		if game == "names" && s.Phase == "play" && s.Until <= time.Now().Unix() {
			s.Phase = "done"
		}
		s.Cards = nil
		s.Votes = nil
		if s.Phase != "done" {
			s.Roles = nil
			s.Answers = nil
		}
		out["state"] = s
	})
	writeJSON(r, out)
}
func (r *request) question(kind string) string {
	q := r.rows("SELECT body FROM arena_questions WHERE kind=$1 ORDER BY random() LIMIT 1", kind)
	if len(q) == 0 {
		fail(422, "مدیر هنوز پرسشی وارد نکرده است.", "An administrator must add prompts first.")
	}
	return q[0]["body"].(string)
}
func (s *tableState) move(r *request, game string, players []int64, me int, op string) {
	if game != "mafia" && game != "names" && game != "bracket" && game != "bingo" && me != s.Turn {
		denied()
	}
	if len(s.History) > 520 {
		invalid()
	}
	value := r.val("value", 0, 500)
	who := r.uid
	note := func(v string) { s.History = append(s.History, fmt.Sprint(who, " · ", v)) }
	switch game {
	case "truth":
		if op == "pick" && s.Prompt == "" {
			s.Prompt = r.question(allowed(value, []string{"truth", "dare"}))
			return
		}
		if op != "answer" || value == "" || s.Prompt == "" {
			invalid()
		}
		r.filterText(value)
		note(s.Prompt + " · " + value)
		s.Prompt = ""
	case "names":
		if op != "answer" || value == "" || s.Until < time.Now().Unix() {
			invalid()
		}
		r.filterText(value)
		s.Answers[who] = value
		if len(s.Answers) == len(players) {
			s.Phase = "done"
		}
		return
	case "chess":
		if op != "move" || len(value) > 5 {
			invalid()
		}
		g := chess.NewGame(chess.UseNotation(chess.UCINotation{}))
		for _, m := range append(s.Moves, value) {
			if g.MoveStr(m) != nil {
				invalid()
			}
		}
		s.Moves = append(s.Moves, value)
		s.Fen = g.FEN()
		note(value)
		if g.Outcome() != chess.NoOutcome {
			s.Phase = "done"
			s.Result = g.Outcome().String()
		}
	case "cards", "bingo":
		if op != "draw" || game == "bingo" && me != 0 {
			denied()
		}
		n := 52
		if game == "bingo" {
			n = 90
		}
		if len(s.Drawn) >= n {
			invalid()
		}
		i := dice(n) + 1
		for slices.Contains(s.Drawn, i) {
			i = dice(n) + 1
		}
		s.Drawn = append(s.Drawn, i)
		note(strconv.Itoa(i))
		if game == "bingo" {
			for _, v := range players {
				win := true
				for _, x := range s.Cards[v] {
					if !slices.Contains(s.Drawn, x) {
						win = false
						break
					}
				}
				if win {
					s.Result += fmt.Sprint("#", v, " ")
					s.Phase = "done"
				}
			}
			return
		}
		if len(s.Drawn) == len(players) {
			high := 0
			for k, x := range s.Drawn {
				if x > high {
					high = x
					s.Result = fmt.Sprint("#", players[k])
				}
			}
			s.Phase = "done"
		}
	case "bracket":
		if me != 0 || !r.gameStaff() || op != "winner" || len(s.Pairs) < 2 {
			denied()
		}
		id := num(value)
		if !slices.Contains(s.Pairs[:2], id) {
			invalid()
		}
		note(fmt.Sprint(s.Pairs[:2], " → ", id))
		s.Next = append(s.Next, id)
		s.Pairs = s.Pairs[2:]
		if len(s.Pairs) < 2 {
			s.Pairs = append(s.Next, s.Pairs...)
			s.Next = nil
		}
		if len(s.Pairs) == 1 {
			s.Phase = "done"
			s.Result = fmt.Sprint("#", s.Pairs[0])
		}
		return
	case "mafia":
		target := num(value)
		if op != "vote" || !slices.Contains(players, target) || slices.Contains(s.Out, target) || slices.Contains(s.Out, who) || s.Phase == "night" && (s.Roles[who] != "mafia" || s.Roles[target] == "mafia") {
			denied()
		}
		s.Votes[who] = target
		count := map[int64]int{}
		var maxVotes int
		var victim int64
		for _, id := range players {
			if slices.Contains(s.Out, id) || s.Phase == "night" && s.Roles[id] != "mafia" {
				continue
			}
			v := s.Votes[id]
			if v == 0 {
				return
			}
			count[v]++
			if count[v] > maxVotes {
				maxVotes = count[v]
				victim = v
			} else if count[v] == maxVotes {
				victim = 0
			}
		}
		if victim != 0 {
			s.Out = append(s.Out, victim)
		}
		s.Votes = map[int64]int64{}
		var mafia, others int
		for _, id := range players {
			if !slices.Contains(s.Out, id) {
				if s.Roles[id] == "mafia" {
					mafia++
				} else {
					others++
				}
			}
		}
		if s.Phase == "night" {
			s.Phase = "day"
		} else {
			s.Phase = "night"
		}
		if mafia == 0 {
			s.Phase = "done"
			s.Result = "citizens"
		} else if mafia >= others {
			s.Phase = "done"
			s.Result = "mafia"
		}
		return
	case "backgammon":
		if !s.backgammon(me, op, value) {
			return
		}
	default:
		invalid()
	}
	s.Turn = (me + 1) % len(players)
}
func (s *tableState) backgammon(me int, op, value string) bool {
	dir, bar, home := 1, 25, 0
	if me == 1 {
		dir, bar, home = -1, 0, 25
	}
	legal := func(from, d int) bool {
		if from < 0 || from > 25 || from == home || s.Board[from]*dir <= 0 || s.Board[bar] != 0 && from != bar {
			return false
		}
		to := from - dir*d
		if to >= 1 && to <= 24 {
			return s.Board[to]*dir >= -1
		}
		dist := from
		if me == 1 {
			dist = 25 - from
		}
		for k := 1; k <= 24; k++ {
			pos := k
			if me == 1 {
				pos = 25 - k
			}
			if s.Board[pos]*dir > 0 && (k > 6 || d > dist && k > dist) {
				return false
			}
		}
		return true
	}
	if op == "roll" && len(s.Dice) == 0 {
		a, b := dice(6)+1, dice(6)+1
		s.Dice = []int{a, b}
		if a == b {
			s.Dice = append(s.Dice, a, b)
		}
	} else if op == "move" {
		var from, d int
		if _, e := fmt.Sscanf(value, "%d %d", &from, &d); e != nil || !slices.Contains(s.Dice, d) || !legal(from, d) {
			invalid()
		}
		s.Board[from] -= dir
		to := from - dir*d
		if to >= 1 && to <= 24 {
			if s.Board[to]*dir == -1 {
				s.Board[to] = 0
				s.Board[home] -= dir
			}
			s.Board[to] += dir
		}
		i := slices.Index(s.Dice, d)
		s.Dice = slices.Delete(s.Dice, i, i+1)
		left := 0
		for _, n := range s.Board {
			if n*dir > 0 {
				left++
			}
		}
		if left == 0 {
			s.Result = fmt.Sprint(me + 1)
			s.Phase = "done"
		}
	} else {
		invalid()
	}
	for _, d := range s.Dice {
		for from := 0; from <= 25; from++ {
			if legal(from, d) {
				return false
			}
		}
	}
	s.Dice = nil
	return true
}
