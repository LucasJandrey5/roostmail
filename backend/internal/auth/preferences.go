package auth

import (
	"net/http"
)

type userPreferences struct {
	RegionalFormat string `json:"regional_format"`
}

func (h *Handler) preferences(w http.ResponseWriter, r *http.Request, user User) {
	var preferences userPreferences
	if r.Method == http.MethodPut {
		if err := decode(w, r, &preferences); err != nil {
			invalidBody(w)
			return
		}
		if preferences.RegionalFormat != "en-US" && preferences.RegionalFormat != "pt-BR" {
			writeError(w, 400, "invalid_request", "Choose a supported regional format.", nil)
			return
		}
		if _, err := h.store.db.Exec(r.Context(), `UPDATE users SET regional_format=$1 WHERE id=$2::uuid AND active`, preferences.RegionalFormat, user.ID); err != nil {
			h.failure(w, err)
			return
		}
	}
	if err := h.store.db.QueryRow(r.Context(), `SELECT regional_format FROM users WHERE id=$1::uuid AND active`, user.ID).Scan(&preferences.RegionalFormat); err != nil {
		h.failure(w, err)
		return
	}
	writeJSON(w, 200, preferences)
}
