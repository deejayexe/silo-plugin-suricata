package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pb "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestPlaybackNoticeRoutes(t *testing.T) {
	var sent int
	var firstSequence int64
	var firstID string
	silo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := "Bearer lectura"
		if r.Method == "POST" || strings.HasSuffix(r.URL.Path, "/command-capabilities") {
			key = "Bearer avisos"
		}
		if r.Header.Get("Authorization") != key {
			t.Error("La clave no corresponde al permiso de la operación")
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case playbackSessionsPath + "/command-capabilities":
			fmt.Fprint(w, `{"available":true,"actions":["message"]}`)
		case playbackSessionsPath:
			if r.URL.Query().Get("cursor") != "" {
				fmt.Fprint(w, `{"items":[],"page":{"has_more":false}}`)
				return
			}
			fmt.Fprint(w, `{"items":[
				{"session_id":"playing","user_id":"9","username":"lucia","has_playback_control":true},
				{"session_id":"paused","has_playback_control":true,"is_paused":true},
				{"session_id":"unsupported","has_playback_control":false},
				{"session_id":"jellyfin","has_playback_control":true,"is_jellyfin_client":true}
			],"page":{"has_more":true,"next_cursor":"next+"}}`)
		case playbackSessionsPath + "/playing/message":
			var body struct {
				ID       string `json:"command_id"`
				Sequence int64  `json:"sequence"`
				Message  string `json:"message"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID == "" || body.Message != "Aviso de prueba" {
				t.Errorf("Mensaje no válido: %+v (%v)", body, err)
			}
			sent++
			if sent == 1 {
				firstSequence, firstID = body.Sequence, body.ID
				w.Header().Set("X-Silo-Latest-Sequence", fmt.Sprint(firstSequence+1))
				w.WriteHeader(409)
				return
			}
			if body.Sequence != firstSequence+2 || body.ID != firstID {
				t.Error("El reintento debe mantener la identidad y respetar la secuencia de Silo")
			}
			w.WriteHeader(202)
			fmt.Fprintf(w, `{"command_id":%q,"sequence":%d,"delivery":"acknowledged"}`, body.ID, body.Sequence)
		default:
			t.Errorf("Ruta de Silo inesperada: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer silo.Close()

	app := &support{config: settings{serverURL: silo.URL, apiKey: "lectura", playbackKey: "avisos"}}
	call := func(method, path, id, role string, query map[string]any, body any, code int) []byte {
		t.Helper()
		params, err := structpb.NewStruct(query)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		response, err := app.Handle(t.Context(), &pb.HandleHTTPRequest{
			Method: method, Path: path, Query: params, Body: data,
			Headers: map[string]string{"X-Silo-User-Id": id, "X-Silo-User-Role": role, "Content-Type": "application/json"},
		})
		if err != nil || response.GetStatusCode() != int32(code) {
			t.Fatalf("%s %s: %v %s", method, path, err, response.GetBody())
		}
		return response.GetBody()
	}
	call("GET", "/playback-sessions", "9", "user", nil, nil, 403)
	call("POST", "/playback-notice", "9", "user", nil, nil, 403)
	var page struct {
		Items []playbackTarget `json:"items"`
		Next  string           `json:"next_cursor"`
	}
	if err := json.Unmarshal(call("GET", "/playback-sessions", "2", "admin", nil, nil, 200), &page); err != nil ||
		len(page.Items) != 1 || page.Items[0].SessionID != "playing" || page.Next != "next+" {
		t.Fatalf("Selección incorrecta: %+v (%v)", page, err)
	}
	call("GET", "/playback-sessions", "2", "admin", map[string]any{"cursor": page.Next}, nil, 200)
	admin := httproute.Viewer{UserID: 2, Admin: true}
	body := func(target playbackIdentity, token string) map[string]any {
		return map[string]any{"target": target, "token": token, "message": "Aviso de prueba"}
	}
	target := page.Items[0].playbackIdentity
	call("POST", "/playback-notice", "2", "admin", nil, body(target, ""), 403)
	changed := target
	changed.SessionID = "paused"
	call("POST", "/playback-notice", "2", "admin", nil, body(changed, app.token(admin)), 403)
	expired := target
	expired.Sequence = time.Now().Add(-time.Hour).UnixMilli()
	expired.Signature = app.signPlaybackTarget(admin, app.config, expired)
	if got := call("POST", "/playback-notice", "2", "admin", nil, body(expired, app.token(admin)), 200); !strings.Contains(string(got), "unavailable") {
		t.Fatalf("Selección vencida: %s", got)
	}
	if got := call("POST", "/playback-notice", "2", "admin", nil, body(target, app.token(admin)), 200); !strings.Contains(string(got), "acknowledged") || sent != 2 {
		t.Fatalf("Confirmación incorrecta: %s (%d intentos)", got, sent)
	}
}

func TestPlaybackNoticeReceipts(t *testing.T) {
	for _, tc := range []struct {
		status  int
		receipt string
		want    string
	}{
		{202, `{"command_id":"test","sequence":1,"delivery":"dispatched"}`, "dispatched"},
		{202, `{"command_id":"other","sequence":1,"delivery":"acknowledged"}`, "unknown"},
		{404, "", "unavailable"},
		{409, "", "unavailable"},
		{403, "", "failed"},
		{429, "", "failed"},
		{503, "", "unknown"},
	} {
		t.Run(fmt.Sprint(tc.status, tc.receipt), func(t *testing.T) {
			var calls int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.receipt)
			}))
			defer server.Close()
			cfg := settings{serverURL: server.URL, playbackKey: "avisos"}
			target := playbackIdentity{SessionID: "playing", CommandID: "test", Sequence: 1}
			if got := deliverPlaybackNotice(t.Context(), cfg, target, "Texto"); got != tc.want || calls != 1 {
				t.Fatalf("Resultado %q en %d envíos, esperado %q en un envío", got, calls, tc.want)
			}
		})
	}
}
