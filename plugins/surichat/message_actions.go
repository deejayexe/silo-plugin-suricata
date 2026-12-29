package main

import (
	"context"
	"crypto/hmac"
	"database/sql"
	"encoding/json"
	"mime"
	"strconv"

	pb "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
)

type messageQuote struct {
	ID      int64  `json:"id"`
	Sender  string `json:"sender"`
	Body    string `json:"body"`
	Deleted bool   `json:"deleted,omitempty"`
}

func migrateMessageActions(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, column := range []struct{ name, migration string }{
		{"author_id", `ALTER TABLE message ADD COLUMN author_id INTEGER NOT NULL DEFAULT 0;
 UPDATE message SET author_id=user_id WHERE from_admin=0;`},
		{"reply_to", `ALTER TABLE message ADD COLUMN reply_to INTEGER`},
		{"automatic", `ALTER TABLE message ADD COLUMN automatic INTEGER NOT NULL DEFAULT 0`},
		{"deleted", `ALTER TABLE message ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0;
 CREATE INDEX message_deletions ON message(user_id,deleted) WHERE deleted>0;`},
	} {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_table_info('message') WHERE name=?)`, column.name).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err := tx.ExecContext(ctx, column.migration); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

type deletionState struct {
	DeleteCursor int64   `json:"delete_cursor"`
	DeletedIDs   []int64 `json:"deleted_ids,omitempty"`
	ResetHistory bool    `json:"reset_history,omitempty"`
}

func readDeletionState(ctx context.Context, db *sql.DB, user int, after string) (deletionState, error) {
	var state deletionState
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(deleted),0) FROM message WHERE user_id=? AND deleted>0`, user).Scan(&state.DeleteCursor); err != nil {
		return state, err
	}
	previous, err := strconv.ParseInt(after, 10, 64)
	if after == "" || previous == state.DeleteCursor && err == nil {
		return state, nil
	}
	// Each removal increments the conversation's counter, independent of when
	// its message was sent. Bound the response when a browser reconnects.
	if err != nil || previous < 0 || previous > state.DeleteCursor || state.DeleteCursor-previous > 256 {
		state.ResetHistory = true
		return state, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT id FROM message WHERE user_id=? AND deleted>0 AND deleted>? AND deleted<=?`, user, previous, state.DeleteCursor)
	if err != nil {
		return state, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return state, err
		}
		state.DeletedIDs = append(state.DeletedIDs, id)
	}
	return state, rows.Err()
}

func (s *support) deleteMessage(ctx context.Context, db *sql.DB, v httproute.Viewer, req *pb.HandleHTTPRequest) *pb.HandleHTTPResponse {
	kind, _, _ := mime.ParseMediaType(httproute.Header(req, "Content-Type"))
	if kind != "application/json" {
		return fail(415, "Se esperaba una solicitud JSON.")
	}
	var input struct {
		User  string
		Token string
		ID    int64
	}
	if len(req.GetBody()) > 2048 || json.Unmarshal(req.GetBody(), &input) != nil || input.ID <= 0 {
		return fail(400, "Solicitud inválida.")
	}
	if !hmac.Equal([]byte(input.Token), []byte(s.token(v))) {
		return fail(403, "La sesión del chat cambió. Vuelve a cargar Surichat.")
	}
	target := v.UserID
	if v.Admin {
		target, _ = strconv.Atoi(input.User)
		if target <= 0 {
			return fail(400, "Selecciona un usuario.")
		}
	} else if input.User != "" && input.User != strconv.Itoa(target) {
		return fail(403, "Solo puedes ver tu conversación.")
	}
	// Keep the ID so quotes, delivery history, and read cursors remain valid.
	// Repeated requests by the author retain the original deletion sequence.
	result, err := db.ExecContext(ctx, `UPDATE message SET
 deleted=CASE WHEN deleted=0 THEN (SELECT COALESCE(MAX(deleted),0)+1 FROM message WHERE user_id=? AND deleted>0) ELSE deleted END,
 body='', reply_to=NULL WHERE user_id=? AND id=? AND author_id=?`, target, target, input.ID, v.UserID)
	if err != nil {
		return databaseError(err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return databaseError(err)
	}
	if count == 0 {
		return fail(404, "No se pudo eliminar el mensaje.")
	}
	return jsonResponse(200, map[string]bool{"ok": true})
}
