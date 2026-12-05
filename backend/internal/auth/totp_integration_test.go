package auth

import (
	"context"
	"encoding/base32"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

func mfaExpect(t *testing.T, status int, body map[string]any, want int) {
	t.Helper()
	if status != want {
		t.Fatalf("status %d, wanted %d: %v", status, want, body)
	}
}
func (b *browser) enroll() ([]byte, []string) {
	b.f.t.Helper()
	status, body := b.post("/auth/mfa/enroll", map[string]any{"password": testPassword})
	mfaExpect(b.f.t, status, body, 200)
	key := body["secret"].(string)
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(key)
	if err != nil {
		b.f.t.Fatal(err)
	}
	if !strings.Contains(body["uri"].(string), "issuer=RoostMail") {
		b.f.t.Fatal("missing issuer")
	}
	status, body = b.post("/auth/mfa/confirm", map[string]any{"code": totpCode(secret, time.Now().Unix()/30, 6)})
	mfaExpect(b.f.t, status, body, 200)
	raw := body["recovery_codes"].([]any)
	codes := make([]string, len(raw))
	for i, v := range raw {
		codes[i] = v.(string)
	}
	return secret, codes
}
func (b *browser) mfaCode(code string) int {
	status, _ := b.post("/auth/mfa/verify", map[string]any{"code": code})
	return status
}
func (b *browser) policy(required bool, code string) int {
	status, _ := b.request("PUT", "/admin/auth-policy", map[string]any{"required": required, "password": testPassword, "code": code}, true)
	return status
}
func (f *fixture) clearMFALimits(user User) {
	keys, _ := f.h.redis.Keys(context.Background(), f.h.prefix+"limit:mfa:*").Result()
	if len(keys) > 0 {
		f.h.redis.Del(context.Background(), keys...)
	}
}
func TestIntegrationMFAEnrollmentChallengeAndRecovery(t *testing.T) {
	f := newFixture(t)
	admin := f.browser()
	user := admin.setup("mfa@example.test")
	prior := admin.cookie()
	if admin.policy(true, "") != 403 {
		t.Fatal("unenrolled administrator enabled mandatory policy")
	}
	secret, codes := admin.enroll()
	if len(codes) != 10 || f.replay(prior) != 401 {
		t.Fatal("enrollment did not rotate/revoke sessions")
	}
	if f.count(`SELECT count(*) FROM user_totp WHERE secret_encrypted=$1`, secret) != 0 {
		t.Fatal("plaintext seed persisted")
	}
	pending := f.browser()
	if pending.login(user.Email, testPassword) != 200 {
		t.Fatal("password rejected")
	}
	status, body := pending.request("GET", "/auth/me", nil, false)
	mfaExpect(t, status, body, 403)
	status, body = pending.request("GET", "/auth/context", nil, false)
	mfaExpect(t, status, body, 200)
	if body["mfa"].(map[string]any)["state"] != "verify" {
		t.Fatal("missing challenge")
	}
	if pending.mfaCode("0000000") != 400 {
		t.Fatal("malformed code accepted")
	}
	if pending.mfaCode(totpCode(secret, time.Now().Unix()/30, 6)) != 400 {
		t.Fatal("enrollment code replay accepted")
	}
	if pending.mfaCode(codes[0]) != 200 {
		t.Fatal("recovery rejected")
	}
	if status, _ := pending.request("GET", "/auth/me", nil, false); status != 200 {
		t.Fatal("MFA session not upgraded")
	}
	next := f.browser()
	next.login(user.Email, testPassword)
	if next.mfaCode(codes[0]) != 400 {
		t.Fatal("recovery replay accepted")
	}
	fresh := totpCode(secret, time.Now().Unix()/30+1, 6)
	if next.mfaCode(fresh) != 200 {
		t.Fatal("valid code rejected")
	}
	expired := f.browser()
	expired.login(user.Email, testPassword)
	f.exec(`UPDATE sessions SET mfa_pending_until=CURRENT_TIMESTAMP-INTERVAL '1 second' WHERE token_hash=$1`, tokenHash(expired.cookie()))
	if status, _ := expired.request("GET", "/auth/me", nil, false); status != 401 {
		t.Fatal("expired challenge authorized")
	}
	f.clearMFALimits(user)
	bad := f.browser()
	bad.login(user.Email, testPassword)
	for i := 0; i < 10; i++ {
		if bad.mfaCode("invalid") != 400 {
			t.Fatal("factor failure not bounded")
		}
	}
	if bad.mfaCode(codes[1]) != 429 {
		t.Fatal("factor throttling missing")
	}
	encoded, _ := json.Marshal(body)
	if strings.Contains(string(encoded), codes[0]) || strings.Contains(string(encoded), base32.StdEncoding.EncodeToString(secret)) {
		t.Fatal("context leaked secrets")
	}
	if f.count(`SELECT count(*) FROM login_attempts WHERE outcome='pending' AND reason_code='password_verified'`) < 1 {
		t.Fatal("password-only success mislabeled")
	}
	if f.count(`SELECT count(*) FROM login_attempts WHERE reason_code='mfa_attempt_limit' AND outcome='throttled'`) != 1 {
		t.Fatal("throttling audit missing")
	}
}

func TestIntegrationMFARequiredPolicyAndPasswordReset(t *testing.T) {
	f := newFixture(t)
	admin := f.browser()
	owner := admin.setup("owner@example.test")
	_, codes := admin.enroll()
	status, body := admin.post("/admin/invitations", map[string]any{"email": "member@example.test"})
	mfaExpect(t, status, body, 201)
	member := f.browser()
	status, body = member.post("/auth/accept-invitation", map[string]any{"name": "Member", "password": testPassword, "token": body["token"]})
	mfaExpect(t, status, body, 201)
	if admin.policy(true, codes[0]) != 200 {
		t.Fatal("required policy rejected")
	}
	if status, _ := member.request("GET", "/auth/me", nil, false); status != 403 {
		t.Fatal("existing session bypassed required enrollment")
	}
	if member.policy(false, "") != 403 {
		t.Fatal("member changed policy")
	}
	_, memberCodes := member.enroll()
	if status, _ := member.request("GET", "/auth/me", nil, false); status != 200 {
		t.Fatal("mandatory enrollment did not unlock")
	}
	status, body = member.post("/auth/mfa/disable", map[string]any{"password": testPassword, "code": memberCodes[0]})
	mfaExpect(t, status, body, 409)
	link, _, err := CreateRecovery(context.Background(), f.db, owner.Email)
	if err != nil {
		t.Fatal(err)
	}
	reset := f.browser()
	status, body = reset.post("/auth/reset-password", map[string]any{"token": link, "password": testPassword})
	mfaExpect(t, status, body, 200)
	if status, _ := reset.request("GET", "/auth/me", nil, false); status != 403 {
		t.Fatal("password recovery bypassed MFA")
	}
	if reset.mfaCode(codes[1]) != 200 {
		t.Fatal("recovered password cannot complete factor")
	}
	if reset.policy(false, codes[2]) != 200 {
		t.Fatal("administrator could not restore optional policy")
	}
	if status, _ := member.post("/auth/mfa/disable", map[string]any{"password": testPassword, "code": memberCodes[0]}); status != 204 {
		t.Fatal("optional disable failed or rejected code was consumed")
	}
	if reset.policy(true, codes[3]) != 200 {
		t.Fatal("could not require enrollment before operator reset")
	}
	if err = ResetTOTP(context.Background(), f.db, owner.Email); err != nil {
		t.Fatal(err)
	}
	if status, _ := reset.request("GET", "/auth/me", nil, false); status != 401 {
		t.Fatal("operator reset retained session")
	}
	if f.count(`SELECT count(*) FROM login_attempts WHERE reason_code='mfa_operator_reset'`) != 1 {
		t.Fatal("operator reset not audited")
	}
	if reset.login(owner.Email, testPassword) != 200 {
		t.Fatal("operator reset prevented password verification")
	}
	_, body = reset.request("GET", "/auth/context", nil, false)
	if body["mfa"].(map[string]any)["state"] != "enroll" {
		t.Fatal("operator reset bypassed required re-enrollment")
	}
}

func TestIntegrationMFARecoveryRegenerationAndOptionalDisable(t *testing.T) {
	f := newFixture(t)
	admin := f.browser()
	user := admin.setup("regenerate@example.test")
	_, codes := admin.enroll()
	second := f.browser()
	second.login(user.Email, testPassword)
	if second.mfaCode(codes[0]) != 200 {
		t.Fatal("could not verify second session")
	}
	status, body := admin.post("/auth/mfa/recovery-codes", map[string]any{"password": testPassword, "code": codes[1]})
	mfaExpect(t, status, body, 200)
	replacement := body["recovery_codes"].([]any)
	if len(replacement) != 10 {
		t.Fatal("replacement code count")
	}
	if status, _ := second.request("GET", "/auth/me", nil, false); status != 401 {
		t.Fatal("code regeneration retained other session")
	}
	status, body = admin.post("/auth/mfa/disable", map[string]any{"password": testPassword, "code": codes[2]})
	mfaExpect(t, status, body, 400)
	status, body = admin.post("/auth/mfa/disable", map[string]any{"password": testPassword, "code": replacement[0]})
	mfaExpect(t, status, body, 204)
	next := f.browser()
	if next.login(user.Email, testPassword) != 200 {
		t.Fatal("optional password rejected")
	}
	if status, _ := next.request("GET", "/auth/me", nil, false); status != 200 {
		t.Fatal("disabled factor still required")
	}
	if f.count(`SELECT count(*) FROM totp_recovery_codes`) != 0 {
		t.Fatal("disable retained recovery hashes")
	}
}

func TestIntegrationMFAEnrollmentBindingExpiryAndRollback(t *testing.T) {
	f := newFixture(t)
	admin := f.browser()
	user := admin.setup("enroll-binding@example.test")
	other := f.browser()
	other.login(user.Email, testPassword)
	status, body := admin.post("/auth/mfa/enroll", map[string]any{"password": testPassword})
	mfaExpect(t, status, body, 200)
	secret, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(body["secret"].(string))
	otp := totpCode(secret, time.Now().Unix()/30, 6)
	status, body = other.post("/auth/mfa/confirm", map[string]any{"code": otp})
	mfaExpect(t, status, body, 400)
	f.exec(`UPDATE totp_enrollments SET expires_at=CURRENT_TIMESTAMP-INTERVAL '1 second'`)
	status, body = admin.post("/auth/mfa/confirm", map[string]any{"code": otp})
	mfaExpect(t, status, body, 400)
	status, body = admin.post("/auth/mfa/enroll", map[string]any{"password": testPassword})
	mfaExpect(t, status, body, 200)
	secret, _ = base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(body["secret"].(string))
	otp = totpCode(secret, time.Now().Unix()/30, 6)
	f.exec(`CREATE FUNCTION reject_enrollment() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.reason_code='mfa_enrolled' THEN RAISE EXCEPTION 'fixture'; END IF; RETURN NEW; END $$`)
	f.exec(`CREATE TRIGGER reject_enrollment BEFORE INSERT ON login_attempts FOR EACH ROW EXECUTE FUNCTION reject_enrollment()`)
	status, body = admin.post("/auth/mfa/confirm", map[string]any{"code": otp})
	mfaExpect(t, status, body, 503)
	if f.count(`SELECT count(*) FROM user_totp`) != 0 || f.count(`SELECT count(*) FROM totp_enrollments`) != 1 {
		t.Fatal("enrollment not rolled back")
	}
	f.exec(`DROP TRIGGER reject_enrollment ON login_attempts`)
	status, body = admin.post("/auth/mfa/confirm", map[string]any{"code": otp})
	mfaExpect(t, status, body, 200)
	status, body = admin.post("/auth/mfa/verify", map[string]any{"unknown": "fixture"})
	mfaExpect(t, status, body, 400)
	status, body = admin.request("POST", "/auth/mfa/verify", map[string]any{"code": "123456"}, false)
	mfaExpect(t, status, body, 403)
	if f.count(`SELECT count(*) FROM login_attempts WHERE reason_code='mfa_invalid_request'`) != 1 || f.count(`SELECT count(*) FROM login_attempts WHERE reason_code='mfa_request_rejected'`) != 1 {
		t.Fatal("rejected MFA requests not audited")
	}
	var audit string
	if err := f.db.QueryRow(context.Background(), `SELECT coalesce(json_agg(a)::text,'[]') FROM login_attempts a`).Scan(&audit); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(audit, base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)) || strings.Contains(audit, testPassword) {
		t.Fatal("authentication audit contains a secret")
	}
}

func TestIntegrationMFAConcurrentRecoveryAndAtomicAudit(t *testing.T) {
	f := newFixture(t)
	admin := f.browser()
	owner := admin.setup("atomic@example.test")
	_, codes := admin.enroll()
	first, second := f.browser(), f.browser()
	first.login(owner.Email, testPassword)
	second.login(owner.Email, testPassword)
	var wg sync.WaitGroup
	results := make(chan int, 2)
	for _, b := range []*browser{first, second} {
		wg.Add(1)
		go func(b *browser) { defer wg.Done(); results <- b.mfaCode(codes[0]) }(b)
	}
	wg.Wait()
	close(results)
	ok, bad := 0, 0
	for status := range results {
		if status == 200 {
			ok++
		} else if status == 400 {
			bad++
		}
	}
	if ok != 1 || bad != 1 {
		t.Fatal("concurrent recovery was not single-use")
	}
	f.exec(`CREATE FUNCTION reject_mfa_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.reason_code='mfa_recovery_used' THEN RAISE EXCEPTION 'fixture audit failure'; END IF; RETURN NEW; END $$`)
	f.exec(`CREATE TRIGGER reject_mfa_audit BEFORE INSERT ON login_attempts FOR EACH ROW EXECUTE FUNCTION reject_mfa_audit()`)
	pending := f.browser()
	pending.login(owner.Email, testPassword)
	token := pending.cookie()
	if pending.mfaCode(codes[1]) != 503 {
		t.Fatal("audit failure did not fail closed")
	}
	if f.count(`SELECT count(*) FROM totp_recovery_codes WHERE code_hash=$1`, tokenHash(recoveryValue(codes[1]))) != 1 {
		t.Fatal("audit rollback consumed recovery")
	}
	if f.replay(token) != 403 {
		t.Fatal("audit rollback elevated challenge")
	}
	f.exec(`DROP TRIGGER reject_mfa_audit ON login_attempts`)
	if pending.mfaCode(codes[1]) != 200 {
		t.Fatal("rolled-back recovery not reusable")
	}
}
