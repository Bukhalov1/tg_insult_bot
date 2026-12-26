package main

import (
	"database/sql"
	"errors"
	"log"
	"time"
)

const emptyJokes = "Шутки кончились.\nТеперь всё серьёзно.\nДобавить новые анекдоты можно через предложку t.me/anecdot_kladez"
const unsent = "SELECT id,text FROM jokes WHERE id NOT IN (SELECT joke_id FROM sent_logs WHERE chat_id=?) ORDER BY RANDOM() LIMIT 1"

type schedule struct {
	greeted string
	checked time.Time
}

func (p *schedule) tick(s *state, now time.Time, send func(outgoing) error) {
	day := now.Format("2006-01-02")
	if now.Hour() == 8 && now.Minute() == 57 && day != p.greeted {
		p.greeted = day
		msg := pick(s.cfg.Morning)
		for id, kind := range s.groups {
			if kind {
				if send(outgoing{chat: id, text: msg}) != nil {
					log.Print("greeting failed")
				}
			}
		}
	}
	if now.Sub(p.checked) < 15*time.Minute {
		return
	}
	p.checked = now
	for id, last := range s.active {
		if now.Sub(last) <= 24*time.Hour {
			continue
		}
		var jokeID int64
		var text string
		err := s.db.QueryRow(unsent, id).Scan(&jokeID, &text)
		if errors.Is(err, sql.ErrNoRows) {
			text = emptyJokes
		} else if err != nil {
			log.Print("jokes lookup failed")
			continue
		}
		if send(outgoing{chat: id, text: text}) != nil {
			log.Print("joke delivery failed")
			continue
		}
		s.active[id] = now
		if err == nil {
			if _, e := s.db.Exec("INSERT INTO sent_logs(joke_id,chat_id) VALUES (?,?)", jokeID, id); e != nil {
				log.Print("joke history write failed")
			}
		}
	}
}
