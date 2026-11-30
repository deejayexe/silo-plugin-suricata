package main

import (
	"bytes"
	"cmp"
	"context"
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
	_ "time/tzdata"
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
	endpoint, token, language, zone string
}

type gotifyChatMessage struct {
	id           int64
	userID       int
	sender, body string
	at           time.Time
}

func newGotifySettings(server, token, language, zone string) (gotifySettings, error) {
	base, err := url.Parse(server)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Hostname() == "" ||
		base.User != nil || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" {
		return gotifySettings{}, errors.New("enter a valid HTTP(S) Gotify server URL")
	}
	if _, err := gotifyApplicationSeed(token); err != nil {
		return gotifySettings{}, err
	}
	if zone == "" {
		zone = "Local"
	}
	if _, err := time.LoadLocation(zone); err != nil {
		return gotifySettings{}, errors.New("enter a valid IANA time zone")
	}
	return gotifySettings{endpoint: base.JoinPath("message").String(), token: token, language: language, zone: zone}, nil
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
	pending, cfg := s.gotifyPending, s.config.gotify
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
	zone, err := time.LoadLocation(cfg.zone)
	if err != nil {
		log.Print("surichat: Gotify time zone is unavailable")
		return
	}
	slices.SortFunc(pending, func(a, b gotifyChatMessage) int {
		return cmp.Or(cmp.Compare(a.userID, b.userID), cmp.Compare(a.id, b.id))
	})
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Second)
	defer cancel()
	for len(pending) > 0 {
		s.mu.Lock()
		current := s.config.gotify == cfg
		s.mu.Unlock()
		if !current {
			return
		}
		if ctx.Err() != nil {
			log.Print("surichat: Gotify notification batch timed out")
			return
		}
		end := 1
		for end < min(gotifyMaxBatch, len(pending)) && pending[end].userID == pending[0].userID {
			end++
		}
		if err := cfg.send(ctx, zone, pending[:end]); err != nil {
			log.Printf("surichat: Gotify: %v", err)
		}
		pending = pending[end:]
	}
}

func (cfg gotifySettings) send(ctx context.Context, zone *time.Location, messages []gotifyChatMessage) error {
	sender := messages[len(messages)-1].sender
	title := sender + " ha escrito en Surichat"
	layout := "02/01/2006 15:04 MST"
	if cfg.language == "en" {
		title = sender + " wrote in Surichat"
		layout = "Jan 2, 2006 15:04 MST"
	}
	lines := make([]string, 0, len(messages))
	for _, message := range messages {
		lines = append(lines, message.body+" ("+message.at.In(zone).Format(layout)+")")
	}
	payload := struct {
		Title    string `json:"title"`
		Message  string `json:"message"`
		Priority int    `json:"priority"`
	}{Title: title, Message: strings.Join(lines, "\n"), Priority: 5}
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
