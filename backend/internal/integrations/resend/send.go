package resend

import (
	"context"
	"strings"
)

// Email contains only immutable delivery content, never credentials.
type Email struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
	HTML    string   `json:"html"`
}

func (c *Client) SendEmail(ctx context.Context, key, idempotency string, email Email) (string, error) {
	if len(idempotency) == 0 || len(idempotency) > 256 || strings.ContainsAny(idempotency, "\r\n") {
		return "", &Error{Code: "provider_invalid_input", Status: 400}
	}
	var result struct {
		ID string `json:"id"`
	}
	err := c.doHeaders(ctx, key, "POST", "/emails", email, &result, 4096, map[string]string{"Idempotency-Key": idempotency})
	if err == nil && (result.ID == "" || len(result.ID) > 128) {
		err = &Error{Code: "provider_response", Status: 502}
	}
	return result.ID, err
}
