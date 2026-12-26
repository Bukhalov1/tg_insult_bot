package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func fixture(t *testing.T) *state {
	d := t.TempDir()
	cfg := config{Owner: 1, Announce: -123, Jokes: []int64{-123}, Kind: []string{"kind"}, Morning: []string{"hello"}, Yes: []string{"yes"}, No: []string{"no"}, Help: "справка", Limit: "limit", Prompts: map[string]string{"китаец": "a", "быков": "b", "малыш": "c"}}
	data, e := json.Marshal(cfg)
	must(t, e)
	must(t, os.WriteFile(filepath.Join(d, "settings"), data, 0600))
	must(t, saveCSV(filepath.Join(d, "list_of_groups.csv"), []string{"-123", "1"}))
	must(t, saveCSV(filepath.Join(d, "list_of_insults.csv"), []string{"слово", "два, три", ""}))
	dir := filepath.Join(d, "joke_collector_bot", "data")
	must(t, os.MkdirAll(dir, 0700))
	db, e := sql.Open("sqlite", filepath.Join(dir, "jokes.db"))
	must(t, e)
	_, e = db.Exec("CREATE TABLE jokes(id INTEGER,text TEXT); CREATE TABLE sent_logs(joke_id INTEGER,chat_id INTEGER); INSERT INTO jokes VALUES(1,'first')")
	must(t, e)
	must(t, db.Close())
	return reopen(t, d)
}
func reopen(t *testing.T, d string) *state {
	s, e := load(d, filepath.Join(d, "settings"))
	must(t, e)
	t.Cleanup(func() { s.db.Close() })
	return s
}
func msg(text string) message { m := message{ID: 51, Text: text}; m.Chat.ID = -123; return m }
func TestInfo(t *testing.T) {
	s := fixture(t)
	for _, cmd := range []string{"оскорбитель инфо", "  ОСКОРБИТЕЛЬ ИНФО  ", "@test_bot /инфо", "/info", "команды", "помощь", "/help"} {
		o := s.handle(msg(cmd), time.Now())
		if len(o) != 1 || o[0].reply != 51 || o[0].text != "справка\n\n📚 Оскорблений в базе: 2" {
			t.Fatalf("%s: %+v", cmd, o)
		}
	}
	for _, w := range []string{"раз, два", "РАЗ, ДВА", "123", "!"} {
		s.handle(msg("добавить оскорбление "+w), time.Now())
	}
	if !strings.HasSuffix(s.info(), ": 3") {
		t.Fatal(s.info())
	}
	s = reopen(t, s.dir)
	if len(s.words) != 3 || s.words[2] != "раз, два" {
		t.Fatal(s.words)
	}
	s.dir = filepath.Join(s.dir, "missing")
	s.add("ошибка")
	if len(s.words) != 3 {
		t.Fatal("failed write advanced count")
	}
}
func TestModesAndReactions(t *testing.T) {
	s := fixture(t)
	handle := func(x string) []outgoing { return s.handle(msg(x), time.Now()) }
	handle("добрый мод")
	if handle("ИИ оскорби его")[0].text != "kind" || handle("добавить оскорбление пример")[0].text != "kind" {
		t.Fatal("kind")
	}
	if !strings.HasSuffix(handle("оскорбитель инфо")[0].text, ": 2") {
		t.Fatal("kind help")
	}
	handle("выключи добрый мод")
	if s.groups[-123] || len(handle("предислово почему-то")) != 0 || len(handle("слово!")) != 1 {
		t.Fatal("word boundary")
	}
	if o := handle("Тест оскорбить 7 раз"); len(o) != 6 || o[0].text != "limit" {
		t.Fatal(o)
	}
	m := msg("ИИ-Быков оскорби её")
	m.Reply = &message{ID: 40}
	if o := s.handle(m, time.Now())[0]; o.reply != 40 || o.fallback != 51 || o.ai.System != "b" {
		t.Fatal(o)
	}
	if len(handle("анекдот дня")) > 0 {
		t.Fatal("unexpected broadcast")
	}
}
func TestSchedule(t *testing.T) {
	s := fixture(t)
	var p schedule
	now := time.Date(2026, 1, 1, 8, 57, 0, 0, time.UTC)
	s.groups[1] = true
	s.active[-123] = now
	var sent []string
	send := func(o outgoing) error { sent = append(sent, o.text); return nil }
	p.tick(s, now, send)
	p.tick(s, now, send)
	p.tick(s, now.Add(25*time.Hour), func(o outgoing) error { return errors.New("offline") })
	p.tick(s, now.Add(26*time.Hour), send)
	p.tick(s, now.Add(51*time.Hour), send)
	if len(sent) != 3 || sent[0] != "hello" || sent[1] != "first" || sent[2] != emptyJokes {
		t.Fatal(sent)
	}
}
func TestTelegramInfo(t *testing.T) {
	s := fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	sent := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data map[string]any
		if json.NewDecoder(r.Body).Decode(&data) != nil {
			t.Error("body")
			return
		}
		switch r.URL.Path {
		case "/getUpdates":
			if data["offset"] == float64(0) {
				w.Write([]byte(`{"ok":true,"result":[{"update_id":23,"message":{"chat":{"id":-123},"message_id":51,"text":"оскорбитель инфо"}}]}`))
			} else {
				<-r.Context().Done()
			}
		case "/sendMessage":
			if data["chat_id"] != float64(-123) {
				t.Error("chat")
			}
			sent <- data["text"].(string)
			w.Write([]byte(`{"ok":true,"result":{}}`))
			cancel()
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer srv.Close()
	api{base: srv.URL + "/"}.poll(ctx, s)
	select {
	case text := <-sent:
		if text != s.info() {
			t.Fatal(text)
		}
	default:
		t.Fatal("no reply")
	}
}
