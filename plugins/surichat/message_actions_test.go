package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	pb "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestReplyAndDeleteMessagesInExistingChat(t *testing.T) {
	ctx := t.Context()
	cfg := settings{database: filepath.Join(t.TempDir(), "chat.sqlite")}
	legacy, err := sql.Open("sqlite", cfg.database)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.ExecContext(ctx, `CREATE TABLE conversation(user_id INTEGER PRIMARY KEY,username TEXT NOT NULL);
 INSERT INTO conversation VALUES(11,'Pedro'),(12,'Lucía');
 CREATE TABLE message(id INTEGER PRIMARY KEY,user_id INTEGER NOT NULL,sender TEXT NOT NULL,
   from_admin INTEGER NOT NULL,body TEXT NOT NULL,sent_at TEXT NOT NULL);
 INSERT INTO message VALUES
   (1,11,'Pedro',0,'Buenos días','2026-11-30T10:00:00Z'),
   (2,11,'Administrador',1,'Mensaje previo','2026-11-30T10:00:01Z'),
   (3,12,'Lucía',0,'Otro chat','2026-11-30T10:00:02Z');`)
	if err != nil {
		legacy.Close()
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	app := &support{config: cfg}
	db, _, err := app.storage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := migrateMessageActions(ctx, db); err != nil {
		t.Fatal(err)
	}

	call := func(method, path string, viewer httproute.Viewer, data map[string]any, status int32) []byte {
		t.Helper()
		role := "user"
		if viewer.Admin {
			role = "admin"
		}
		req := &pb.HandleHTTPRequest{Method: method, Path: path, Headers: map[string]string{
			"X-Silo-User-Id": strconv.Itoa(viewer.UserID), "X-Silo-User-Role": role,
			"X-Silo-User-Name": viewer.UserName, "Content-Type": "application/json",
		}}
		if method == http.MethodGet {
			req.Query, err = structpb.NewStruct(data)
		} else {
			if _, exists := data["token"]; !exists {
				data["token"] = app.token(viewer)
			}
			req.Body, err = json.Marshal(data)
		}
		if err != nil {
			t.Fatal(err)
		}
		response, err := app.Handle(ctx, req)
		if err != nil || response.GetStatusCode() != status {
			t.Fatalf("%s %s returned %d, want %d: %s (%v)", method, path, response.GetStatusCode(), status, response.GetBody(), err)
		}
		return response.GetBody()
	}
	type chatState struct {
		Messages   []chatMessage
		ChatUnread int `json:"chat_unread"`
		deletionState
	}
	state := func(viewer httproute.Viewer, query map[string]any) chatState {
		t.Helper()
		var data chatState
		if err := json.Unmarshal(call("GET", "/state", viewer, query, 200), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	user := httproute.Viewer{UserID: 11, UserName: "Pedro"}
	admin := httproute.Viewer{UserID: 1, UserName: "Administrador", Admin: true}
	secondAdmin := httproute.Viewer{UserID: 2, UserName: admin.UserName, Admin: true}
	call("POST", "/send", admin, map[string]any{"user": "11", "body": "Incorrecta", "reply_to": 3}, 409)
	call("POST", "/send", admin, map[string]any{"user": "11", "body": "¿En qué puedo ayudarte?", "reply_to": 1}, 201)
	view := state(user, nil)
	if len(view.Messages) != 3 || view.Messages[0].Reply == nil || view.Messages[0].Reply.Body != "Buenos días" ||
		view.Messages[0].CanDelete || !view.Messages[2].CanDelete || view.DeleteCursor != 0 {
		t.Fatalf("wrong reply or ownership: %+v", view)
	}
	replyID := view.Messages[0].ID
	call("POST", "/delete", secondAdmin, map[string]any{"user": "11", "id": replyID}, 404)
	call("POST", "/delete", admin, map[string]any{"user": "11", "id": 2}, 404)
	call("POST", "/delete", user, map[string]any{"id": 3}, 404)
	call("POST", "/delete", user, map[string]any{"id": 1, "token": "wrong"}, 403)
	call("POST", "/delete", user, map[string]any{"id": 1}, 200)
	call("POST", "/delete", user, map[string]any{"id": 1}, 200)

	view = state(admin, map[string]any{"user": "11", "after_delete": "0"})
	if view.ChatUnread != 0 || view.DeleteCursor != 1 || len(view.DeletedIDs) != 1 || view.DeletedIDs[0] != 1 ||
		len(view.Messages) != 3 || !view.Messages[2].Deleted || view.Messages[2].Body != "" ||
		view.Messages[0].Reply == nil || !view.Messages[0].Reply.Deleted || view.Messages[0].Reply.Body != "" || !view.Messages[0].CanDelete {
		t.Fatalf("deleted text or state did not update: %+v", view)
	}
	// A browser on an older page also receives removals outside that page.
	older := state(admin, map[string]any{"user": "11", "before": "1", "after_delete": "0"})
	if len(older.Messages) != 0 || len(older.DeletedIDs) != 1 || older.DeletedIDs[0] != 1 {
		t.Fatalf("deletion was limited to the current page: %+v", older)
	}
	call("POST", "/send", admin, map[string]any{"user": "11", "body": "Cita antigua", "reply_to": 1}, 409)
	call("POST", "/delete", admin, map[string]any{"user": "11", "id": replyID}, 200)
	view = state(user, map[string]any{"after_delete": "1"})
	if view.ChatUnread != 1 || len(view.DeletedIDs) != 1 || view.DeletedIDs[0] != replyID || view.DeleteCursor != 2 {
		t.Fatalf("removal affected the wrong unread message: %+v", view)
	}

	var reminders int
	if err := db.QueryRowContext(ctx, `WITH pending AS (`+pendingReminders+`) SELECT COUNT(*) FROM pending WHERE id IN (?,?)`,
		time.Now().Add(time.Hour).UTC().Format(time.RFC3339), time.Now().Unix(), 1, replyID).Scan(&reminders); err != nil || reminders != 0 {
		t.Fatalf("deleted messages eligible for email: %d (%v)", reminders, err)
	}
	live, err := liveGotifyMessages(ctx, db, []gotifyChatMessage{{id: 1}, {id: 3}})
	if err != nil || len(live) != 1 || live[0].id != 3 {
		t.Fatalf("deleted message still pending in Gotify: %+v (%v)", live, err)
	}
}
