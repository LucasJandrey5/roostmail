package notifications

import (
	"strings"
	"testing"
	"time"
)

func TestLocalizedMessageAndUntrustedBrowser(t *testing.T) {
	en, pt := catalog("en"), catalog("pt-BR")
	if len(en) != len(pt) {
		t.Fatal("catalog mismatch")
	}
	for key, value := range en {
		if value == "" || pt[key] == "" {
			t.Fatal("missing message", key)
		}
	}
	at := time.Date(2026, 12, 3, 15, 4, 5, 0, time.FixedZone("local", -3*3600))
	for _, locale := range []string{"en", "pt-BR", "unsupported"} {
		m := render("RoostMail <security@example.test>", "https://app.example.test", "owner@example.test", locale, "", "<script>https://attacker.example/</script>", at)
		if strings.Contains(m.HTML, "attacker") || strings.Contains(m.Text, "attacker") || !strings.Contains(m.Text, "18:04:05") || !strings.Contains(m.Text, "https://app.example.test/login") {
			t.Fatal("unsafe or incomplete content")
		}
		if locale == "pt-BR" && m.Subject != "Novo acesso ao RoostMail" {
			t.Fatal("wrong language")
		}
		if locale == "unsupported" && !strings.Contains(m.HTML, `lang="en"`) {
			t.Fatal("missing default locale")
		}
	}
	if browserName("Chrome/ Safari/ Edg/", "unknown") != "Microsoft Edge" || browserName("CriOS/ Safari/", "unknown") != "Chrome" {
		t.Fatal("browser summary order")
	}
}
