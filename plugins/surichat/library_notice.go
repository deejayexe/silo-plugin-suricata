package main

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	pb "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtime"
	"google.golang.org/protobuf/types/known/structpb"
)

const libraryNoticeEvent = "plugin.local.suripanel.library-access"
const libraryNoticeText = "El acceso a tus bibliotecas está pausado. Escribe aquí para contactar con un administrador de Silo."

func (s *support) HandleEvent(ctx context.Context, req *pb.HandleEventRequest) (*pb.HandleEventResponse, error) {
	out := &pb.HandleEventResponse{}
	if req.GetEventName() != libraryNoticeEvent {
		return out, nil
	}
	fields := req.GetPayload().GetFields()
	userID, userErr := strconv.Atoi(fields["user_id"].GetStringValue())
	revisionText := fields["revision"].GetStringValue()
	revision, revisionErr := strconv.ParseInt(revisionText, 10, 64)
	paused, validState := fields["paused"].GetKind().(*structpb.Value_BoolValue)
	name := strings.TrimSpace(fields["username"].GetStringValue())
	if userErr != nil || userID < 1 || revisionErr != nil || revision < 1 || !validState || utf8.RuneCountInString(name) > 320 {
		return out, nil
	}
	if name == "" {
		name = "Silo #" + strconv.Itoa(userID)
	}
	db, _, err := s.storage(ctx)
	if err != nil {
		return nil, err
	}
	if err := recordLibraryNotice(ctx, db, userID, name, revision, paused.BoolValue); err != nil {
		return nil, err
	}
	if host := runtime.Host(); host != nil {
		err := host.PublishEventTo(ctx, "local.suripanel", "library-access-received", map[string]any{
			"user_id": strconv.Itoa(userID), "revision": revisionText,
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func recordLibraryNotice(ctx context.Context, db *sql.DB, userID int, name string, revision int64, paused bool) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updated, err := tx.ExecContext(ctx, `INSERT INTO library_notice (user_id,revision,paused) VALUES (?,?,?)
	  ON CONFLICT(user_id) DO UPDATE SET revision=excluded.revision,paused=excluded.paused
	  WHERE excluded.revision>library_notice.revision`, userID, revision, paused)
	if err != nil {
		return err
	}
	changed, err := updated.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 0 && paused {
		if _, err := tx.ExecContext(ctx, `INSERT INTO conversation(user_id,username) VALUES (?,?) ON CONFLICT(user_id) DO NOTHING`, userID, name); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO message(user_id,sender,from_admin,body,sent_at,automatic)
		  VALUES (?,'Surichat',1,?,?,1)`, userID, libraryNoticeText, time.Now().UTC().Truncate(time.Second).Format(time.RFC3339)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
