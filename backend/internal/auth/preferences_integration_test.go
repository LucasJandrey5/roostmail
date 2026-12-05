package auth

import "testing"

func TestIntegrationRegionalPreferences(t *testing.T) {
	f := newFixtureAt(t, 22)
	admin := f.browser()
	admin.setup("admin@example.test")
	path := "/auth/preferences"
	if status, _ := f.browser().request("GET", path, nil, false); status != 401 {
		t.Fatalf("anonymous preferences: %d", status)
	}
	if status, result := admin.request("GET", path, nil, false); status != 200 || result["regional_format"] != "en-US" {
		t.Fatalf("default preferences: %d %v", status, result)
	}
	if status, _ := admin.request("PUT", path, map[string]any{"regional_format": "pt-BR"}, false); status != 403 {
		t.Fatalf("missing CSRF accepted: %d", status)
	}
	for _, body := range []map[string]any{
		{"regional_format": "fr-FR"}, {}, {"regional_format": nil},
		{"regional_format": "pt-BR", "user_id": "someone-else"},
	} {
		if status, _ := admin.request("PUT", path, body, true); status != 400 {
			t.Fatalf("invalid preference accepted: %d", status)
		}
	}
	if status, result := admin.request("PUT", path, map[string]any{"regional_format": "pt-BR"}, true); status != 200 || result["regional_format"] != "pt-BR" {
		t.Fatalf("save preferences: %d %v", status, result)
	}
	otherSession := f.browser()
	if status := otherSession.login("admin@example.test", testPassword); status != 200 {
		t.Fatalf("second session: %d", status)
	}
	if status, result := otherSession.request("GET", path, nil, false); status != 200 || result["regional_format"] != "pt-BR" {
		t.Fatalf("preference not durable across sessions: %d %v", status, result)
	}
	status, invitation := admin.post("/admin/invitations", map[string]any{"email": "member@example.test"})
	if status != 201 {
		t.Fatalf("invitation: %d", status)
	}
	member := f.browser()
	if status, _ := member.post("/auth/accept-invitation", map[string]any{"token": invitation["token"], "name": "Member", "password": testPassword}); status != 201 {
		t.Fatalf("accept invitation: %d", status)
	}
	if status, result := member.request("GET", path, nil, false); status != 200 || result["regional_format"] != "en-US" {
		t.Fatalf("preferences leaked between accounts: %d %v", status, result)
	}
	if status, _ := member.request("PUT", path, map[string]any{"regional_format": "pt-BR"}, true); status != 200 {
		t.Fatalf("member cannot save own preference: %d", status)
	}
	if status, _ := member.request("PUT", path, map[string]any{"regional_format": "en-US"}, true); status != 200 {
		t.Fatalf("member cannot change own preference: %d", status)
	}
	if status, result := admin.request("GET", path, nil, false); status != 200 || result["regional_format"] != "pt-BR" {
		t.Fatalf("member changed administrator preference: %d %v", status, result)
	}
}
