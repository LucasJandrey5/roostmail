package inboxes

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"roostmail/backend/internal/auth"
)

type NavigationPreference struct {
	InboxID string `json:"inbox_id"`
	Color   string `json:"color"`
}

type NavigationInput struct {
	Items []NavigationPreference `json:"items"`
}

func validNavigation(in NavigationInput) bool {
	if in.Items == nil || len(in.Items) > 1000 {
		return false
	}
	seen := make(map[string]bool, len(in.Items))
	for _, item := range in.Items {
		id := strings.ToLower(item.InboxID)
		if !validID(id) || seen[id] {
			return false
		}
		seen[id] = true
		switch item.Color {
		case "neutral", "blue", "violet", "green", "amber", "rose", "teal", "orange", "slate":
		default:
			return false
		}
	}
	return true
}

// SaveNavigation replaces only the session owner's preferences. Inbox locks
// serialize with assignment/deactivation changes; no mail state is mutated.
func (s *Service) SaveNavigation(ctx context.Context, actor string, in NavigationInput) error {
	if !validID(actor) || !validNavigation(in) {
		return ErrForbidden
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Serialize concurrent replacements without upgrading the authority row lock.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('inbox-navigation:' || $1,0))`, actor); err != nil {
		return err
	}
	var role string
	err = tx.QueryRow(ctx, `SELECT role FROM users WHERE id=$1::uuid AND active FOR SHARE`, actor).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return err
	}
	ids := make([]string, len(in.Items))
	for i, item := range in.Items {
		ids[i] = item.InboxID
	}
	rows, err := tx.Query(ctx, `SELECT i.id`+accessible+` AND i.id=ANY($2::uuid[]) ORDER BY i.id FOR SHARE OF i`, actor, ids)
	if err != nil {
		return err
	}
	found := 0
	for rows.Next() {
		found++
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if found != len(ids) {
		return ErrNotFound
	}
	// The locking SELECT may have waited behind a membership transaction whose
	// changes were not visible in its original snapshot. Recheck after obtaining
	// every inbox lock; assignment writers now cannot change access until commit.
	if err = tx.QueryRow(ctx, `SELECT count(*)`+accessible+` AND i.id=ANY($2::uuid[])`, actor, ids).Scan(&found); err != nil {
		return err
	}
	if found != len(ids) {
		return ErrNotFound
	}
	if _, err = tx.Exec(ctx, `DELETE FROM inbox_navigation_preferences WHERE user_id=$1::uuid`, actor); err != nil {
		return err
	}
	for position, item := range in.Items {
		if _, err = tx.Exec(ctx, `INSERT INTO inbox_navigation_preferences(user_id,inbox_id,position,color) VALUES($1::uuid,$2::uuid,$3,$4)`, actor, item.InboxID, position, item.Color); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (h *Handler) navigation(w http.ResponseWriter, r *http.Request, u auth.User) {
	var in NavigationInput
	// A full ordered snapshot supports up to 1,000 boxes within a bounded body.
	if !decodeBounded(w, r, &in, 131072) {
		return
	}
	if !validNavigation(in) {
		fail(w, 400, "invalid_request", "Choose valid inboxes and supported colors.", nil)
		return
	}
	if err := h.service.SaveNavigation(r.Context(), u.ID, in); err != nil {
		h.failure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
