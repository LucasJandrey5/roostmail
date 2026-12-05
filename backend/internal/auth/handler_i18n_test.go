package auth

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"roostmail/backend/internal/platform/validation"
)

func TestValidationResponsePreservesLegacyFieldsAndAddsCodes(t *testing.T) {
	recorder := httptest.NewRecorder()
	fields := accountFields("", "private-invalid-email", "short-secret")
	writeError(recorder, 400, "validation_failed", "Check the highlighted fields.", fields)
	var body struct {
		Code        string            `json:"code"`
		Fields      map[string]string `json:"fields"`
		FieldErrors validation.Fields `json:"field_errors"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 400 || body.Code != "validation_failed" || len(body.Fields) != 3 || len(body.FieldErrors) != 3 {
		t.Fatalf("invalid validation response: %s", recorder.Body.String())
	}
	if body.Fields["email"] != "Enter a valid email address." || body.FieldErrors["email"].Code != "email" {
		t.Fatal("legacy diagnostics or email code changed")
	}
	length := body.FieldErrors["name"]
	if length.Code != "invalid_length" || length.Params["min"] != 1 || length.Params["max"] != 100 {
		t.Fatalf("invalid length metadata: %#v", length)
	}
	if strings.Contains(recorder.Body.String(), "private-invalid-email") || strings.Contains(recorder.Body.String(), "short-secret") {
		t.Fatal("validation response echoed submitted values")
	}
}

func TestErrorWithoutFieldsKeepsNullLegacyFields(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeError(recorder, 401, "invalid_credentials", "Email or password is incorrect.", nil)
	var body map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if string(body["fields"]) != "null" || body["field_errors"] != nil {
		t.Fatal("optional metadata changed the existing null-field contract")
	}
}
