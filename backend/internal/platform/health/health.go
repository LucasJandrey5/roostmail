package health

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

type Check func(context.Context) error

type Report struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}

type Checker struct {
	Checks  map[string]Check
	Timeout time.Duration
}

func (c Checker) Report(ctx context.Context) Report {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	report := Report{Status: "ok", Checks: make(map[string]string, len(c.Checks))}
	var mutex sync.Mutex
	var group sync.WaitGroup
	for name, check := range c.Checks {
		group.Go(func() {
			state := "ok"
			if err := check(ctx); err != nil {
				state = "unavailable"
			}
			mutex.Lock()
			report.Checks[name] = state
			if state != "ok" {
				report.Status = "unavailable"
			}
			mutex.Unlock()
		})
	}
	group.Wait()
	return report
}

func (c Checker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	report := c.Report(r.Context())
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if report.Status != "ok" {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	_ = json.NewEncoder(w).Encode(report)
}
