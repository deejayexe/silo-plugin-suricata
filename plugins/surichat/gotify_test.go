package main

import (
	"crypto"
	"crypto/ed25519"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	pb "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/manifest"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestGotifyNotificationsFromChat(t *testing.T) {
	type notification struct {
		Title   string
		Message string
	}
	inbox := make(chan notification, 8)
	gotify := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/gotify/message" || r.URL.RawQuery != "" || r.Header.Get("X-Gotify-Key") != "Alegacy123" {
			t.Error("unexpected Gotify request")
		}
		var msg notification
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			t.Error(err)
		}
		inbox <- msg
		w.Write([]byte(`{"id":1}`))
	}))
	defer gotify.Close()

	app := &support{}
	entries := []*pb.ConfigEntry{
		{Key: "support", Value: &structpb.Struct{Fields: map[string]*structpb.Value{
			"database": structpb.NewStringValue(filepath.Join(t.TempDir(), "chat.sqlite")),
		}}},
		{Key: "gotify", Value: &structpb.Struct{Fields: map[string]*structpb.Value{
			"enabled": structpb.NewBoolValue(true), "server_url": structpb.NewStringValue(gotify.URL + "/gotify"),
			"app_token": structpb.NewStringValue("Alegacy123"), "language": structpb.NewStringValue("es"),
			"read_notices": structpb.NewBoolValue(true),
			"time_zone":    structpb.NewStringValue("Ignored/LegacySetting"),
		}}},
	}
	if err := app.configure(t.Context(), entries); err != nil {
		t.Fatal(err)
	}
	db, cfg, err := app.storage(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if cfg.gotify.endpoint == "" || cfg.mail.enabled {
		t.Fatal("Gotify should work independently of email")
	}
	send := func(id int, name, role, body, target, token string, want int32) {
		t.Helper()
		if token == "" {
			token = app.token(httproute.Viewer{UserID: id, Admin: role == "admin"})
		}
		encoded, err := json.Marshal(map[string]string{"body": body, "user": target, "token": token})
		if err != nil {
			t.Fatal(err)
		}
		resp, err := app.Handle(t.Context(), &pb.HandleHTTPRequest{Method: "POST", Path: "/send", Body: encoded, Headers: map[string]string{
			"X-Silo-User-Id": strconv.Itoa(id), "X-Silo-User-Name": name, "X-Silo-User-Role": role, "Content-Type": "application/json",
		}})
		if err != nil || resp.GetStatusCode() != want {
			t.Fatalf("send status %d, want %d (%v)", resp.GetStatusCode(), want, err)
		}
	}
	send(3, "Pedro", "user", "Mensaje rechazado", "", "invalid", 403)
	send(3, "Pedro", "user", "Buenos días", "", "", 201)
	send(7, "Lucía", "user", "Otro chat", "", "", 201)
	send(3, "Pedro", "user", "Tengo un problema\nY otra consulta", "", "", 201)
	send(2, "Admin", "admin", "Respuesta del administrador", "3", "", 201)
	send(2, "Admin", "admin", "Otra respuesta", "3", "", 201)

	admin := httproute.Viewer{UserID: 2, Admin: true}
	pedro := httproute.Viewer{UserID: 3, UserName: "Pedro"}
	readThrough := func(viewer httproute.Viewer, user string, want int64) {
		t.Helper()
		out := app.state(t.Context(), db, viewer, user, "", "")
		var data struct {
			Through int64 `json:"recipient_read_through"`
		}
		if err := json.Unmarshal(out.Body, &data); err != nil || out.StatusCode != 200 || data.Through != want {
			t.Fatalf("unexpected read cursor: %s (%v)", out.Body, err)
		}
	}
	mark := func(viewer httproute.Viewer, user string, through int64, want int32) {
		t.Helper()
		encoded, err := json.Marshal(map[string]any{"token": app.token(viewer), "user": user, "through": through})
		if err != nil {
			t.Fatal(err)
		}
		out := app.markRead(t.Context(), db, cfg.gotify, viewer, &pb.HandleHTTPRequest{
			Body: encoded, Headers: map[string]string{"Content-Type": "application/json"},
		})
		if out.StatusCode != want {
			t.Fatalf("HTTP %d, want %d: %s", out.StatusCode, want, out.Body)
		}
	}
	readThrough(admin, "3", 0)
	mark(admin, "3", 3, 200)
	readThrough(pedro, "", 3)
	mark(pedro, "7", 5, 403)
	mark(pedro, "", 3, 200)  // The user's own messages do not trigger a receipt.
	mark(pedro, "", 99, 400) // An invalid cursor cannot trigger a notice.
	mark(pedro, "", 5, 200)
	readThrough(admin, "3", 5)
	readThrough(admin, "7", 0)
	mark(pedro, "", 5, 200)
	mark(pedro, "", 4, 200)

	rows, err := db.Query("SELECT sender, body, sent_at FROM message WHERE from_admin=0 ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	want := make(map[string][]string)
	for rows.Next() {
		var name, body, at string
		if err := rows.Scan(&name, &body, &at); err != nil {
			t.Fatal(err)
		}
		sent, err := time.Parse(time.RFC3339, at)
		if err != nil {
			t.Fatal(err)
		}
		title := name + " ha escrito en Surichat"
		want[title] = append(want[title], body+" ("+sent.Local().Format("02/01/2006 15:04 MST")+")")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(want["Pedro ha escrito en Surichat"]) != 2 || len(want["Lucía ha escrito en Surichat"]) != 1 {
		t.Fatal("the original chat messages were not saved")
	}
	want["Pedro ha leído respuestas en Surichat"] = []string{"Ha leído 2 respuestas."}
	deadline := time.After(gotifyBatchDelay + 5*time.Second)
	for range 3 {
		select {
		case received := <-inbox:
			if lines, ok := want[received.Title]; !ok || received.Message != strings.Join(lines, "\n") {
				t.Fatalf("wrong notification: %+v", received)
			}
			delete(want, received.Title)
		case <-deadline:
			t.Fatal("did not receive the expected Gotify notifications")
		}
	}
	app.mu.Lock()
	defer app.mu.Unlock()
	if len(app.gotifyPending) != 0 {
		t.Fatal("unexpected notification in the pending queue")
	}
}

func TestGotifyEnhancedTokenAndEnglishNotification(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	private := base64.RawURLEncoding.EncodeToString(seed)
	public := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	at := time.Date(2026, time.July, 25, 11, 34, 0, 0, time.UTC)
	wantMessage := "Buenos días (" + at.Local().Format("Jan 2, 2006 15:04 MST") + ")"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("X-Gotify-Key")
		parts := strings.Split(header, ".")
		if strings.Contains(header, private) || len(parts) != 4 || parts[0] != "gtfya" || parts[1] != base64.RawURLEncoding.EncodeToString(public) {
			t.Error("request did not use a signed application token")
			return
		}
		seconds, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || time.Since(time.Unix(seconds, 0)).Abs() > 10*time.Second {
			t.Error("signed token does not have a fresh timestamp")
		}
		signature, err := base64.RawURLEncoding.DecodeString(parts[3])
		digest := sha512.Sum512([]byte("iat=" + parts[2]))
		if err != nil || ed25519.VerifyWithOptions(public, digest[:], signature, &ed25519.Options{Hash: crypto.SHA512}) != nil {
			t.Error("Gotify would reject the signature")
		}
		var got struct{ Title, Message string }
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil || got.Title != "Pedro wrote in Surichat" || got.Message != wantMessage {
			t.Errorf("wrong notification: %+v (%v)", got, err)
		}
		w.Write([]byte(`{"id":2}`))
	}))
	defer server.Close()
	cfg, err := newGotifySettings(server.URL, "gtfya."+private, "en")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.send(t.Context(), []gotifyChatMessage{{sender: "Pedro", body: "Buenos días", at: at}}); err != nil {
		t.Fatal(err)
	}
}

func TestGotifyConfigProtectsTokenAndRejectsRedirects(t *testing.T) {
	raw, err := assets.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := manifest.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := manifest.Validate(spec); err != nil {
		t.Fatal(err)
	}
	var secret bool
	for _, section := range spec.GetGlobalConfigSchema() {
		if section.GetKey() != "gotify" {
			continue
		}
		if section.GetTitle() != "Gotify notifications (optional)" {
			t.Fatal("Gotify settings should be labeled optional")
		}
		for _, field := range section.GetAdminForm().GetFields() {
			if field.GetKey() == "time_zone" {
				t.Fatal("Gotify should use the server's local time")
			}
			if field.GetKey() == "app_token" {
				secret = field.GetSecret() && field.GetControl() == pb.AdminFormControl_ADMIN_FORM_CONTROL_PASSWORD
			}
		}
	}
	if !secret {
		t.Fatal("Gotify token must be a secret password field")
	}
	for _, token := range []string{"gtfya.invalid", "gtfyc.invalid", "legacy\r\nsecret", ""} {
		if _, err := newGotifySettings("https://gotify.example.test", token, "es"); err == nil {
			t.Error("invalid application token accepted")
		}
	}
	redirected := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("Gotify credential sent to a redirected destination")
	}))
	defer redirected.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, redirected.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	cfg, err := newGotifySettings(server.URL, "Alegacy123", "es")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.send(t.Context(), []gotifyChatMessage{{body: "Hola", at: time.Now()}}); err == nil || strings.Contains(err.Error(), "Alegacy123") {
		t.Fatal("redirect should fail without exposing the token")
	}
}
