package inboxes

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"roostmail/backend/internal/platform/validation"
)

func TestInboxValidationResponseHasStructuredErrors(t *testing.T) {
	name, address := "", "private-invalid-address"
	in := Input{Name: &name, Address: &address}
	recorder := httptest.NewRecorder()
	fail(recorder, 400, "validation_failed", "Check the highlighted fields.", in.validate(true))
	var body struct {
		Fields      map[string]string `json:"fields"`
		FieldErrors validation.Fields `json:"field_errors"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.FieldErrors["address"].Code != "ascii_email" || body.FieldErrors["name"].Code != "inbox_name" || body.FieldErrors["name"].Params["max"] != 100 {
		t.Fatalf("missing inbox validation codes: %#v", body.FieldErrors)
	}
	if len(body.Fields) != 3 || strings.Contains(recorder.Body.String(), address) {
		t.Fatal("legacy fields missing or validation echoed the rejected input")
	}
	recorder = httptest.NewRecorder()
	(&Handler{}).failure(recorder, ErrConflict)
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 409 || body.FieldErrors["address"].Code != "address_in_use" {
		t.Fatal("duplicate address response lost its actionable field error")
	}
}
