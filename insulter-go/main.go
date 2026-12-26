package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
)

type update struct {
	ID      int64 `json:"update_id"`
	Message *message
}

func (a api) poll(ctx context.Context, s *state) {
	var offset int64
	var clock schedule
	var wg sync.WaitGroup
	// Only the poll loop mutates state. Workers send immutable responses in chat order.
	var lanes [8]chan outgoing
	for i := range lanes {
		lanes[i] = make(chan outgoing, 32)
		wg.Add(1)
		go func(q <-chan outgoing) {
			defer wg.Done()
			for o := range q {
				if ctx.Err() != nil {
					return
				}
				if err := a.send(ctx, o); err != nil {
					log.Print("send failed: ", err)
				}
			}
		}(lanes[i])
	}
	defer func() {
		for _, q := range lanes {
			close(q)
		}
		wg.Wait()
	}()
	ready := false
	for ctx.Err() == nil {
		var updates []update
		err := a.telegram(ctx, "getUpdates", map[string]any{"offset": offset, "timeout": 20, "allowed_updates": []string{"message"}}, &updates)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Print("poll failed: ", err)
			wait(ctx, 3*time.Second)
			continue
		}
		if !ready {
			log.Print("Telegram polling ready")
			ready = true
		}
		for _, u := range updates {
			if m := u.Message; m != nil {
				for _, o := range s.handle(*m, time.Now()) {
					select {
					case lanes[uint64(o.chat)%uint64(len(lanes))] <- o:
					case <-ctx.Done():
						return
					}
				}
			}
			offset = u.ID + 1
		}
		clock.tick(s, time.Now(), func(o outgoing) error { return a.send(ctx, o) })
	}
}
func main() {
	check := flag.Bool("check", false, "validate data and getMe without polling")
	flag.Parse()
	token, key, err := credentials()
	if err != nil || token == "" || key == "" {
		log.Fatal("missing .env credentials")
	}
	s, err := load(".", "insult-settings.json")
	if err != nil {
		log.Fatal("startup: ", err)
	}
	defer s.db.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	a := api{"https://api.telegram.org/bot" + token + "/", "https://api.deepseek.com/chat/completions", key}
	var me struct {
		Bot bool `json:"is_bot"`
	}
	if err = a.telegram(ctx, "getMe", map[string]any{}, &me); err != nil || !me.Bot {
		log.Fatal("Telegram verification failed")
	}
	log.Printf("Telegram connected; groups=%d entries=%d time=%s", len(s.groups), len(s.words), time.Now().Format("15:04 MST"))
	if *check {
		lines := strings.Split(s.info(), "\n")
		fmt.Println(lines[len(lines)-1])
		return
	}
	a.poll(ctx, s)
}
