package main

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	gotifyBatchDelay = 5 * time.Second
	gotifyMaxPending = 128
	gotifyMaxBatch   = 8
)

var gotifyHTTP = &http.Client{
	Timeout: 4 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type gotifySettings struct {
	endpoint, token, language string
	readNotices               bool
}

type gotifyChatMessage struct {
	id           int64
	userID       int
	sender, body string
	at           time.Time
	readCount    int
}

func newGotifySettings(server, token, language string) (gotifySettings, error) {
	base, err := url.Parse(server)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Hostname() == "" ||
		base.User != nil || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" {
		return gotifySettings{}, errors.New("enter a valid HTTP(S) Gotify server URL")
	}
	if _, err := gotifyApplicationSeed(token); err != nil {
		return gotifySettings{}, err
	}
	return gotifySettings{endpoint: base.JoinPath("message").String(), token: token, language: language}, nil
}

func (s *support) queueGotify(cfg gotifySettings, message gotifyChatMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.config.gotify != cfg {
		return
	}
	if len(s.gotifyPending) >= gotifyMaxPending {
		log.Print("surichat: Gotify notification queue is full")
		return
	}
	s.gotifyPending = append(s.gotifyPending, message)
	if !s.gotifyActive {
		s.gotifyActive = true
		time.AfterFunc(gotifyBatchDelay, s.flushGotify)
	}
}

func (s *support) flushGotify() {
	s.mu.Lock()
	pending, cfg, db := s.gotifyPending, s.config.gotify, s.db
	s.gotifyPending = nil
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.gotifyActive = len(s.gotifyPending) != 0
		if s.gotifyActive {
			time.AfterFunc(gotifyBatchDelay, s.flushGotify)
		}
	}()

	if len(pending) == 0 {
		return
	}
	slices.SortFunc(pending, func(a, b gotifyChatMessage) int {
		return cmp.Or(cmp.Compare(a.userID, b.userID), cmp.Compare(a.id, b.id))
	})
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Second)
	defer cancel()
	for len(pending) > 0 {
		if ctx.Err() != nil {
			log.Print("surichat: Gotify notification batch timed out")
			return
		}
		end := 1
		reads := pending[0].readCount > 0
		for end < min(gotifyMaxBatch, len(pending)) && pending[end].userID == pending[0].userID &&
			(pending[end].readCount > 0) == reads {
			end++
		}
		messages := pending[:end]
		if !reads {
			var err error
			messages, err = liveGotifyMessages(ctx, db, messages)
			if err != nil {
				log.Print("surichat: Gotify: could not check pending chat messages")
				return
			}
		}
		s.mu.Lock()
		current := s.config.gotify == cfg
		s.mu.Unlock()
		if !current {
			return
		}
		if len(messages) != 0 {
			if err := cfg.send(ctx, messages); err != nil {
				log.Printf("surichat: Gotify: %v", err)
			}
		}
		pending = pending[end:]
	}
}

func liveGotifyMessages(ctx context.Context, db *sql.DB, messages []gotifyChatMessage) ([]gotifyChatMessage, error) {
	var args []any
	for _, message := range messages {
		args = append(args, message.id)
	}
	placeholders := strings.Repeat("?,", len(args)-1) + "?"
	rows, err := db.QueryContext(ctx, `SELECT id FROM message WHERE deleted=0 AND id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	live := make(map[int64]bool, len(messages))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		live[id] = true
	}
	return slices.DeleteFunc(messages, func(message gotifyChatMessage) bool { return !live[message.id] }), rows.Err()
}

func (cfg gotifySettings) send(ctx context.Context, messages []gotifyChatMessage) error {
	sender := messages[len(messages)-1].sender
	if messages[0].readCount > 0 {
		count := 0
		for _, message := range messages {
			count += message.readCount
		}
		title, body := sender+" ha leído tu respuesta en Surichat", "Ha leído 1 respuesta."
		if count > 1 {
			title, body = sender+" ha leído respuestas en Surichat", fmt.Sprintf("Ha leído %d respuestas.", count)
		}
		if cfg.language == "en" {
			title, body = sender+" read your reply in Surichat", "1 reply read."
			if count > 1 {
				title, body = sender+" read replies in Surichat", fmt.Sprintf("%d replies read.", count)
			}
		}
		return cfg.sendNotification(ctx, title, body)
	}
	title := sender + " ha escrito en Surichat"
	layout := "02/01/2006 15:04 MST"
	if cfg.language == "en" {
		title = sender + " wrote in Surichat"
		layout = "Jan 2, 2006 15:04 MST"
	}
	lines := make([]string, 0, len(messages))
	for _, message := range messages {
		lines = append(lines, message.body+" ("+message.at.Local().Format(layout)+")")
	}
	return cfg.sendNotification(ctx, title, strings.Join(lines, "\n"))
}

func (cfg gotifySettings) sendNotification(ctx context.Context, title, text string) error {
	payload := struct {
		Title    string `json:"title"`
		Message  string `json:"message"`
		Priority int    `json:"priority"`
	}{Title: title, Message: text, Priority: 5}
	body, err := json.Marshal(payload)
	if err != nil {
		return errors.New("could not encode notification")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("could not create notification request")
	}
	key, err := gotifyApplicationHeader(cfg.token, time.Now())
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Gotify-Key", key)
	resp, err := gotifyHTTP.Do(req)
	if err != nil {
		return errors.New("could not reach the notification server")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("notification rejected (HTTP %d)", resp.StatusCode)
	}
	var receipt struct{ ID int64 }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&receipt); err != nil || receipt.ID <= 0 {
		return errors.New("notification server did not confirm delivery")
	}
	return nil
}
