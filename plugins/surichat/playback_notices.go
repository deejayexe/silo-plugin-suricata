package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	pb "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
	"github.com/google/uuid"
)

const playbackSessionsPath = "/api/v2/admin/sessions"
const playbackTicketLifetime = 10 * time.Minute
const playbackMaxSequence = 1<<53 - 1

var playbackSessionID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_:-]{0,127}$`)
var playbackClient = &http.Client{
	Timeout: 7 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type playbackIdentity struct {
	SessionID string `json:"session_id"`
	CommandID string `json:"command_id"`
	Sequence  int64  `json:"sequence"`
	Signature string `json:"signature"`
}

type playbackTarget struct {
	playbackIdentity
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Profile  string `json:"profile_name"`
	Device   string `json:"device"`
	Media    string `json:"media_title"`
}

func (s *support) signPlaybackTarget(viewer httproute.Viewer, cfg settings, identity playbackIdentity) string {
	mac := hmac.New(sha256.New, s.csrfKey[:])
	fmt.Fprintf(mac, "playback:%s:%q:%q:%q:%d", s.token(viewer), cfg.serverURL, identity.SessionID, identity.CommandID, identity.Sequence)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *support) playbackSessions(ctx context.Context, cfg settings, viewer httproute.Viewer, cursor string) *pb.HandleHTTPResponse {
	if len(cursor) > 4096 {
		return fail(400, "Solicitud inválida.")
	}
	if cursor == "" {
		var capability struct {
			Available bool     `json:"available"`
			Actions   []string `json:"actions"`
		}
		resp, err := playbackRequest(ctx, cfg.serverURL, cfg.playbackKey, http.MethodGet, playbackSessionsPath+"/command-capabilities", nil)
		if err != nil {
			return fail(502, "No se pudo consultar la reproducción en Silo.")
		}
		err = decodePlaybackResponse(resp, &capability)
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return fail(502, "Revisa el permiso admin:sessions:control de la clave de avisos.")
		}
		if err != nil || !capability.Available || !slices.Contains(capability.Actions, "message") {
			return fail(503, "Esta instalación de Silo no ofrece avisos de reproducción.")
		}
	}
	query := url.Values{"limit": {"100"}}
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	resp, err := playbackRequest(ctx, cfg.serverURL, cfg.apiKey, http.MethodGet, playbackSessionsPath+"?"+query.Encode(), nil)
	if err != nil {
		return fail(502, "No se pudo consultar la reproducción en Silo.")
	}
	var page struct {
		Items []struct {
			SessionID string `json:"session_id"`
			UserID    string `json:"user_id"`
			Username  string `json:"username"`
			Profile   string `json:"profile_name"`
			Device    string `json:"client_label"`
			Client    string `json:"client_name"`
			Platform  string `json:"device_platform"`
			Media     string `json:"media_title"`
			Paused    bool   `json:"is_paused"`
			Control   bool   `json:"has_playback_control"`
			Jellyfin  bool   `json:"is_jellyfin_client"`
		} `json:"items"`
		Page struct {
			Next string `json:"next_cursor"`
			More bool   `json:"has_more"`
		} `json:"page"`
	}
	err = decodePlaybackResponse(resp, &page)
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return fail(502, "Revisa el permiso admin:monitor:read de la clave de lectura.")
	}
	if err != nil || page.Items == nil || (page.Page.More && (page.Page.Next == "" || page.Page.Next == cursor)) {
		return fail(502, "No se pudo consultar la reproducción en Silo.")
	}
	targets := make([]playbackTarget, 0, len(page.Items))
	issued := time.Now().UnixMilli()
	for _, session := range page.Items {
		if session.Paused || !session.Control || session.Jellyfin || !playbackSessionID.MatchString(session.SessionID) {
			continue
		}
		id, err := uuid.NewRandom()
		if err != nil {
			return fail(500, "No se pudo preparar el aviso de reproducción.")
		}
		device := session.Device
		if device == "" {
			device = session.Client
		}
		if device == "" {
			device = session.Platform
		}
		target := playbackTarget{
			playbackIdentity: playbackIdentity{SessionID: session.SessionID, CommandID: id.String(), Sequence: issued},
			UserID:           session.UserID, Username: session.Username, Profile: session.Profile, Device: device, Media: session.Media,
		}
		target.Signature = s.signPlaybackTarget(viewer, cfg, target.playbackIdentity)
		targets = append(targets, target)
	}
	return jsonResponse(200, map[string]any{"items": targets, "next_cursor": page.Page.Next})
}

func (s *support) sendPlaybackNotice(ctx context.Context, cfg settings, viewer httproute.Viewer, req *pb.HandleHTTPRequest) *pb.HandleHTTPResponse {
	kind, _, _ := mime.ParseMediaType(httproute.Header(req, "Content-Type"))
	if kind != "application/json" {
		return fail(415, "Se esperaba una solicitud JSON.")
	}
	var input struct {
		Target  playbackIdentity `json:"target"`
		Message string           `json:"message"`
		Token   string           `json:"token"`
	}
	if len(req.GetBody()) > 16000 || json.Unmarshal(req.GetBody(), &input) != nil {
		return fail(400, "Solicitud inválida.")
	}
	if !hmac.Equal([]byte(input.Token), []byte(s.token(viewer))) ||
		!hmac.Equal([]byte(input.Target.Signature), []byte(s.signPlaybackTarget(viewer, cfg, input.Target))) {
		return fail(403, "La sesión del chat cambió. Vuelve a cargar Surichat.")
	}
	target := input.Target
	if !playbackSessionID.MatchString(target.SessionID) || target.Sequence <= 0 ||
		time.Since(time.UnixMilli(target.Sequence)) > playbackTicketLifetime {
		return playbackResult("unavailable")
	}
	message := strings.TrimSpace(input.Message)
	if message == "" || utf8.RuneCountInString(message) > 2000 {
		return fail(400, "Escribe entre 1 y 2000 caracteres.")
	}
	result := deliverPlaybackNotice(ctx, cfg, target, message)
	return playbackResult(result)
}

func deliverPlaybackNotice(ctx context.Context, cfg settings, target playbackIdentity, message string) string {
	command := struct {
		CommandID string `json:"command_id"`
		Sequence  int64  `json:"sequence"`
		Title     string `json:"title"`
		Message   string `json:"message"`
	}{target.CommandID, target.Sequence, "Surichat", message}

	for attempt := 0; attempt < 2; attempt++ {
		payload, err := json.Marshal(command)
		if err != nil {
			return "failed"
		}
		resp, err := playbackRequest(ctx, cfg.serverURL, cfg.playbackKey, http.MethodPost, playbackSessionsPath+"/"+url.PathEscape(target.SessionID)+"/message", payload)
		if err != nil {
			return "unknown"
		}
		var receipt struct {
			CommandID string `json:"command_id"`
			Sequence  int64  `json:"sequence"`
			Delivery  string `json:"delivery"`
		}
		err = decodePlaybackResponse(resp, &receipt)
		switch resp.StatusCode {
		case 200, 202:
			if err != nil || receipt.CommandID != command.CommandID || receipt.Sequence != command.Sequence {
				return "unknown"
			}
			if receipt.Delivery == "acknowledged" || receipt.Delivery == "dispatched" {
				return receipt.Delivery
			}
			return "unknown"
		case 409:
			// A stale command with this header was refused before dispatch.
			floor, err := strconv.ParseInt(resp.Header.Get("X-Silo-Latest-Sequence"), 10, 64)
			if attempt == 0 && err == nil && floor >= command.Sequence && floor < playbackMaxSequence {
				command.Sequence = floor + 1
				continue
			}
			if err == nil {
				return "failed"
			}
			return "unavailable"
		case 404, 410:
			return "unavailable"
		}
		if resp.StatusCode >= 500 {
			return "unknown"
		}
		return "failed"
	}
	return "failed"
}

func playbackResult(result string) *pb.HandleHTTPResponse {
	return jsonResponse(200, map[string]string{"result": result})
}

func playbackRequest(ctx context.Context, server, key, method, path string, body []byte) (*http.Response, error) {
	base, err := url.Parse(server)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" ||
		base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("invalid Silo URL")
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base.String(), "/")+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return playbackClient.Do(req)
}

func decodePlaybackResponse(resp *http.Response, data any) error {
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Silo API: HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(data)
}
