package mail

import "context"

type PlacementInput struct {
	Folder    string   `json:"folder"`
	ThreadIDs []string `json:"thread_ids"`
}

type PlacementResult struct {
	InboxID      string   `json:"inbox_id"`
	ListRevision string   `json:"list_revision"`
	Threads      []Thread `json:"threads"`
}

// Place atomically organizes conversations locally, independently of provider readiness.
// Repeated desired placement is a no-op; conflicting actions follow commit order.
func (s *Service) Place(ctx context.Context, actor, inbox string, in PlacementInput) (PlacementResult, error) {
	out := PlacementResult{InboxID: inbox, Threads: []Thread{}}
	tx, authority, e := s.begin(ctx, actor, inbox, true)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if !authority.active || !authority.send {
		return out, errForbidden
	}
	if (in.Folder != "inbox" && in.Folder != "archive" && in.Folder != "trash") || len(in.ThreadIDs) < 1 || len(in.ThreadIDs) > 100 {
		return out, errInvalid
	}
	seen := map[string]bool{}
	for _, id := range in.ThreadIDs {
		if !validID(id) || seen[id] {
			return out, errInvalid
		}
		seen[id] = true
	}
	// Ingestion takes the inbox state lock before conversation locks as well.
	if _, e = tx.Exec(ctx, `SELECT 1 FROM mail_inbox_state WHERE inbox_id=$1::uuid FOR UPDATE`, inbox); e != nil {
		return out, e
	}
	changed := false
	for _, id := range in.ThreadIDs {
		thread, err := getThread(ctx, tx, actor, inbox, id)
		if err != nil {
			return out, err
		}
		if thread.Folder != in.Folder {
			// Delete may move any conversation to Trash. Restore may recover Trash,
			// while archive still cannot rescue Spam or Trash implicitly.
			canMove := in.Folder == "trash" ||
				(in.Folder == "inbox" && thread.Folder == "trash") ||
				thread.Folder == "inbox" || thread.Folder == "archive"
			if !canMove {
				return out, errConflict
			}
			var version string
			e = tx.QueryRow(ctx, `UPDATE mail_threads SET folder=$3,folder_version=folder_version+1,
 folder_changed_at=now(),updated_at=now(),archive_cutoff_at=CASE WHEN $3='archive' THEN GREATEST(now(),last_activity_at) ELSE NULL END
 WHERE inbox_id=$1::uuid AND id=$2::uuid RETURNING folder_version::text`, inbox, id, in.Folder).Scan(&version)
			if e != nil {
				return out, e
			}
			if _, e = tx.Exec(ctx, `INSERT INTO mail_folder_events(inbox_id,thread_id,actor_id,old_folder,new_folder,version,reason)
 VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,$6::bigint,'user_move')`, inbox, id, actor, thread.Folder, in.Folder, version); e != nil {
				return out, e
			}
			changed = true
		}
		thread, e = getThread(ctx, tx, actor, inbox, id)
		if e != nil {
			return out, e
		}
		out.Threads = append(out.Threads, thread)
	}
	if changed {
		if _, e = tx.Exec(ctx, `UPDATE mail_inbox_state SET list_revision=list_revision+1,updated_at=now() WHERE inbox_id=$1::uuid`, inbox); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `SELECT pg_notify('roostmail_mail_changed',$1)`, inbox); e != nil {
			return out, e
		}
	}
	if e = tx.QueryRow(ctx, `SELECT list_revision::text FROM mail_inbox_state WHERE inbox_id=$1::uuid`, inbox).Scan(&out.ListRevision); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
