package main

import (
	"fmt"
	"log"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type message struct {
	ID    int64 `json:"message_id"`
	Chat  struct{ ID int64 }
	Text  string
	Reply *message `json:"reply_to_message"`
}
type outgoing struct {
	chat, reply, fallback int64
	text                  string
	ai                    *prompt
	pause                 time.Duration
}

var (
	mention   = regexp.MustCompile("^@[a-zA-Z0-9_]+[[:space:]]*")
	aiCommand = regexp.MustCompile("(?i)^ии(?:[- ](китаец|быков|малыш|оскорбитель))?[- ,:]+(?:оскорби|оскорбление)(?:[[:space:]]+(.+))?$")
	multi     = regexp.MustCompile("^(.*?)оскорбить[[:space:]]+([0-9]+)[[:space:]]+раз")
	argument  = regexp.MustCompile("(^|[^" + boundary + "])аргумент($|[^" + boundary + "])")
	questions = regexp.MustCompile("(^|[^" + boundary + "-])(почему|зачем|отчего)($|[^" + boundary + "-])")
	ending    = regexp.MustCompile("(^|[^" + boundary + "])(да|нет)[[:space:]!?.)]*$")
)

func (s *state) info() string {
	return fmt.Sprintf("%s\n\n📚 Оскорблений в базе: %d", strings.TrimSpace(s.cfg.Help), len(s.words))
}
func (s *state) handle(m message, now time.Time) []outgoing {
	id := m.Chat.ID
	if _, ok := s.active[id]; ok {
		s.active[id] = now
	}
	if err := s.register(id); err != nil {
		log.Print("cannot save group list")
	}
	raw := strings.TrimSpace(m.Text)
	if raw == "" {
		return nil
	}
	text := strings.ToLower(raw)
	cmd := strings.TrimLeft(mention.ReplaceAllString(raw, ""), "/")
	lower := strings.ToLower(cmd)
	kind := s.groups[id]
	reply := func(t string) outgoing { return outgoing{chat: id, reply: m.ID, text: t} }
	one := func(t string) []outgoing { return []outgoing{reply(t)} }
	refuse := func() []outgoing { return one(pick(s.cfg.Kind)) }
	switch lower {
	case "оскорбитель инфо", "инфо", "помощь", "команды", "help", "info":
		return one(s.info())
	}
	const add = "добавить оскорбление"
	if strings.HasPrefix(lower, add) {
		if kind {
			return refuse()
		}
		return one(s.add(strings.Trim(strings.TrimPrefix(lower, add), " \t\n\r.,:;!?\"'«»`~-_")))
	}
	switch {
	case strings.Contains(text, "выключи добрый мод"), strings.Contains(text, "злой мод"), strings.Contains(text, "обычный мод"):
		s.groups[id] = false
		return one("Добрый мод выключен, приготовьтесь к оскорблениям!")
	case strings.Contains(text, "добрый мод"):
		s.groups[id] = true
		return one("Возрадуемся! Добрый мод включен!")
	}
	if a := aiCommand.FindStringSubmatch(cmd); a != nil {
		if kind {
			return refuse()
		}
		target := strings.Trim(a[2], " .!?\"'«»`~")
		out := reply("")
		switch strings.ToLower(target) {
		case "", "его", "ее", "её", "их", "этого":
			target = ""
			out.reply = m.ID - 1
			if m.Reply != nil {
				out.reply = m.Reply.ID
			}
			out.fallback = m.ID
		}
		out.ai = s.makePrompt(strings.ToLower(a[1]), target)
		word := s.choose()
		out.text = "Ну ты " + word + "!"
		if target != "" {
			out.text = target + ", ты " + word + "!"
		}
		return []outgoing{out}
	}
	var out []outgoing
	if strings.Contains(text, "оскорби его") {
		if kind {
			return refuse()
		}
		out = append(out, outgoing{chat: id, reply: m.ID - 1, fallback: m.ID, text: "Ну ты " + s.choose()})
	}
	if a := multi.FindStringSubmatch(text); a != nil {
		if kind {
			return refuse()
		}
		n, _ := strconv.Atoi(a[2])
		if n > 5 {
			out = append(out, outgoing{chat: id, text: s.cfg.Limit})
		}
		for i := 0; i < min(n, 5); i++ {
			o := outgoing{chat: id, text: strings.TrimSpace(a[1]) + " " + s.choose()}
			if i > 0 {
				o.pause = time.Duration(1+rand.IntN(15)) * 100 * time.Millisecond
			}
			out = append(out, o)
		}
	}
	if strings.Contains(text, "оскорби себя") {
		if kind {
			return refuse()
		}
		out = append(out, outgoing{chat: id, text: fmt.Sprintf("Я бот-оскорбитель этого чата [%d], и я еще тот %s", id, s.choose())})
	}
	if strings.Contains(text, "анекдот дня") && id == s.cfg.Owner {
		if kind {
			return refuse()
		}
		for group := range s.groups {
			out = append(out, outgoing{chat: group, text: "Ты - " + s.choose() + ", если не посмеёшься над анедотом дня! Кстати вот он.\n" + m.Text})
		}
	}
	if s.match != nil {
		if a := s.match.FindStringSubmatch(text); a != nil {
			found := s.originals[a[2]]
			if kind {
				out = append(out, reply("Ужас! "+found+"? Не стоит так ругаться..."))
			} else {
				out = append(out, reply(found+"? А ты тогда "+s.choose()+"!"))
			}
		}
	}
	if argument.MatchString(text) {
		if kind {
			out = append(out, refuse()...)
		} else {
			out = append(out, reply("Аргумент не нужен, пидор обнаружен!"))
		}
	}
	if a := questions.FindStringSubmatch(text); a != nil {
		if kind {
			out = append(out, refuse()...)
		} else {
			prefix := map[string]string{"почему": "Потому что ты ", "зачем": "Затем что ты ", "отчего": "От того что ты "}
			out = append(out, reply(prefix[a[2]]+s.choose()+"!"))
		}
	}
	if a := ending.FindStringSubmatch(text); a != nil && !kind && rand.IntN(5) == 0 {
		answers := s.cfg.Yes
		if a[2] == "нет" {
			answers = s.cfg.No
		}
		out = append(out, reply(pick(answers)+"!"))
	}
	if strings.HasPrefix(text, "анонс:") {
		out = append(out, outgoing{chat: s.cfg.Announce, text: raw[len("анонс:"):] + "!"})
	}
	return out
}
