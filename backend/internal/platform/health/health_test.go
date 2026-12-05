package health

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReadinessReportsDependencyFailureWithoutLeakingDetails(t *testing.T) {
	checker := Checker{Timeout: time.Second, Checks: map[string]Check{
		"postgresql": func(context.Context) error { return nil },
		"redis":      func(context.Context) error { return errors.New("secret connection details") },
	}}
	response := httptest.NewRecorder()
	checker.ServeHTTP(response, httptest.NewRequest("GET", "/api/v1/health/ready", nil))
	if response.Code != 503 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected uncached 503 response, got %d", response.Code)
	}
	if strings.Contains(response.Body.String(), "secret") {
		t.Fatal("dependency details leaked into a public response")
	}
	var report Report
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Status != "unavailable" || report.Checks["postgresql"] != "ok" || report.Checks["redis"] != "unavailable" {
		t.Fatalf("incorrect dependency report: %+v", report)
	}
}

func TestReadinessCancelsSlowChecks(t *testing.T) {
	checker := Checker{Timeout: 20 * time.Millisecond, Checks: map[string]Check{
		"worker": func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() },
	}}
	if report := checker.Report(context.Background()); report.Status != "unavailable" {
		t.Fatalf("expected timeout failure, got %+v", report)
	}
}
