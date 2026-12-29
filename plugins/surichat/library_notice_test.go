package main

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"testing"

	pb "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestLibraryNoticeDeliveryAndRenewal(t *testing.T) {
	ctx := t.Context()
	s := &support{config: settings{database: filepath.Join(t.TempDir(), "chat.sqlite")}}
	db, _, err := s.storage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	event := func(name string, revision int, paused bool) {
		t.Helper()
		payload, err := structpb.NewStruct(map[string]any{"user_id": "42", "username": "Alicia",
			"revision": strconv.Itoa(revision), "paused": paused})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.HandleEvent(ctx, &pb.HandleEventRequest{EventName: name, Payload: payload}); err != nil {
			t.Fatal(err)
		}
	}
	type view struct {
		Paused   bool          `json:"library_paused"`
		Messages []chatMessage `json:"messages"`
		Unread   int           `json:"unread"`
	}
	state := func(userID int) view {
		t.Helper()
		response := s.state(ctx, db, httproute.Viewer{UserID: userID}, "", "", "")
		var v view
		if response.StatusCode != 200 || json.Unmarshal(response.Body, &v) != nil {
			t.Fatalf("Estado de Surichat inválido: %s", response.Body)
		}
		return v
	}
	event("plugin.other.library-access", 10, true)
	if v := state(42); v.Paused || len(v.Messages) != 0 {
		t.Fatalf("Un emisor externo cambió el chat: %+v", v)
	}
	event(libraryNoticeEvent, 1, true)
	event(libraryNoticeEvent, 1, true)
	if v := state(42); !v.Paused || v.Unread != 1 || len(v.Messages) != 1 || !v.Messages[0].Automatic {
		t.Fatalf("El aviso debe mostrarse una sola vez: %+v", v)
	}
	if v := state(43); v.Paused || len(v.Messages) != 0 {
		t.Fatalf("La pausa debe ser privada: %+v", v)
	}
	event(libraryNoticeEvent, 2, false)
	event(libraryNoticeEvent, 1, true)
	if v := state(42); v.Paused || len(v.Messages) != 1 {
		t.Fatalf("El aviso fijo debe desaparecer conservando el historial: %+v", v)
	}
}
