package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"
)

type prompt struct{ System, User string }

func (s *state) makePrompt(style, target string) *prompt {
	if style == "" {
		style = pick([]string{"китаец", "быков", "малыш", "оскорбитель"})
	}
	system := s.cfg.Prompts[style]
	if style == "оскорбитель" {
		var sample []string
		for _, i := range rand.Perm(len(s.words))[:min(len(s.words), 3+rand.IntN(3))] {
			sample = append(sample, fmt.Sprintf("%q", s.words[i]))
		}
		system = "Ты бот-оскорбитель. Составь хлёсткое, смешное оскорбление, обязательно гармонично совместив в одну связную фразу следующие слова или выражения: " + strings.Join(sample, ", ") + ". Напиши только само оскорбление без лишних слов, вступлений и пояснений."
	}
	user := "Оскорби человека. Формат ответа строго: 'Ты - текст оскорбления'."
	if target != "" {
		user = fmt.Sprintf("Оскорби человека по имени %s. Формат ответа строго: '%s, ты - текст оскорбления'.", target, target)
	}
	if style == "китаец" {
		user = "Сделай дурацкое оскорбление, начиная со слов 'Ты ...'."
		if target != "" {
			user = fmt.Sprintf("Сделай дурацкое оскорбление с обращением по имени/кличке: %s. В стиле: '%s, ты такой ...'.", target, target)
		}
	}
	return &prompt{system, user}
}

type api struct{ base, aiURL, key string }
type envelope struct {
	OK         bool
	ErrorCode  int `json:"error_code"`
	Result     json.RawMessage
	Parameters struct {
		Retry int `json:"retry_after"`
	}
}

func post(ctx context.Context, url, key string, data, result any) error {
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return errors.New("bad request")
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("connection failed")
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(result)
}
func (a api) telegram(ctx context.Context, method string, body any, result any) error {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	var e envelope
	if err := post(ctx, a.base+method, "", body, &e); err != nil {
		return err
	}
	if !e.OK {
		return apiError{e.ErrorCode, e.Parameters.Retry}
	}
	if result != nil {
		return json.Unmarshal(e.Result, result)
	}
	return nil
}

type apiError struct{ code, retry int }

func (e apiError) Error() string { return fmt.Sprintf("Telegram status %d", e.code) }
func (a api) generate(ctx context.Context, p *prompt) string {
	if a.key == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	body := map[string]any{"model": "deepseek-chat", "max_tokens": 180, "temperature": 1,
		"messages": []map[string]string{{"role": "system", "content": p.System}, {"role": "user", "content": p.User}}}
	var r struct {
		Choices []struct{ Message struct{ Content string } }
	}
	if post(ctx, a.aiURL, a.key, body, &r) != nil || len(r.Choices) == 0 {
		return ""
	}
	return strings.Trim(r.Choices[0].Message.Content, " \t\n\r\"'«»")
}
func wait(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
func (a api) send(ctx context.Context, o outgoing) error {
	if o.pause > 0 && !wait(ctx, o.pause) {
		return ctx.Err()
	}
	if o.ai != nil {
		if text := a.generate(ctx, o.ai); text != "" {
			o.text = text
		} else {
			log.Print("AI unavailable, using dictionary")
		}
	}
	payload := map[string]any{"chat_id": o.chat, "text": o.text}
	if o.reply > 0 {
		payload["reply_parameters"] = map[string]int64{"message_id": o.reply}
	}
	for attempt := 0; attempt < 3; attempt++ {
		err := a.telegram(ctx, "sendMessage", payload, nil)
		e, ok := err.(apiError)
		switch {
		case ok && e.code == 400 && o.fallback > 0:
			payload["reply_parameters"] = map[string]int64{"message_id": o.fallback}
			o.fallback = 0
		case ok && e.retry > 0 && e.retry <= 30:
			if !wait(ctx, time.Duration(e.retry)*time.Second) {
				return ctx.Err()
			}
		default:
			return err
		}
	}
	return errors.New("send retries exhausted")
}
