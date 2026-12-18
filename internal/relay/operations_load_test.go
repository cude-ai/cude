package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOperationalLoad(t *testing.T) {
	h := newHub(directory(t))
	if err := os.Chmod(h.dir, 0700); err != nil {
		t.Fatal(err)
	}
	h.schedule = &scheduler{policy: defaultScheduling(), jobs: map[string]dispatchJob{}}
	now := time.Now().UTC()
	for i := range 100 {
		id := fmt.Sprint(i)
		h.machines[id] = &machine{State: State{Slots: 5}, seen: now}
	}
	for i := range 10000 {
		id := fmt.Sprint(i)
		at := now.Add(-time.Duration(i%60) * time.Second)
		j := dispatchJob{jobSummary: jobSummary{
			ID: id, Created: at, Runner: fmt.Sprint(i % 100), Title: "private task details",
		}}
		switch {
		case i < 400:
			j.Status = "running"
			j.Until = now.Add(90 * time.Second)
		case i < 8400:
			j.Status = "completed"
			j.Updated = now
		default:
			j.Status = "queued"
		}
		if i < 8400 {
			j.Attempts = []dispatchAttempt{{Start: now}}
		}
		h.schedule.jobs[id] = j
	}
	server := httptest.NewServer(h.handler())
	defer server.Close()
	client := server.Client()
	client.Timeout = 10 * time.Second
	const readers, rounds = 8, 8
	times := make(chan time.Duration, readers*rounds)
	var wg sync.WaitGroup
	for range readers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range rounds {
				start := time.Now()
				req, err := http.NewRequest(http.MethodPost, server.URL+"/api/operations", strings.NewReader("{}"))
				if err != nil {
					t.Error(err)
					return
				}
				req.Header.Set("Authorization", "Bearer "+h.admin)
				resp, err := client.Do(req)
				if err != nil {
					t.Error(err)
					return
				}
				var v operationalSnapshot
				err = json.NewDecoder(resp.Body).Decode(&v)
				resp.Body.Close()
				if err != nil || resp.StatusCode != 200 || !v.Ready || v.Registered != 100 || v.Completed != 8000 || v.Samples != 8400 || v.Queued != 1600 || v.Active != 400 || v.Available != 100 || v.Reserved != 400 {
					t.Errorf("inconsistent diagnostics %v, %v", v, err)
					return
				}
				times <- time.Since(start)
			}
		}()
	}
	wg.Wait()
	close(times)
	var samples []time.Duration
	for d := range times {
		samples = append(samples, d)
	}
	if len(samples) != readers*rounds {
		t.Fatal("incomplete sample")
	}
	slices.Sort(samples)
	p95 := samples[(95*len(samples)-1)/100]
	t.Logf("HTTP diagnostics, 100 Runners, 10000 synthetic jobs, %d readers, %d requests, p95 %s, max %s", readers, len(samples), p95, samples[len(samples)-1])
	if p95 > 2*time.Second {
		t.Fatal("diagnostics exceeded the two-second test target")
	}
}

func TestOperationalRecovery(t *testing.T) {
	h, state, key, dsn := scheduleFixture(t)
	approveFixture(t, h, state)
	first := pullFixture(t, h, key, workPoll{Free: true}).Offer
	if first == nil {
		t.Fatal("no lease")
	}
	q := h.schedule
	expired := q.jobs[first.ID].Until.Add(time.Second)
	lost, cancel := context.WithCancel(t.Context())
	cancel()
	if q.sweep(lost, expired) == nil || q.jobs[first.ID].Lease != first.Lease || !q.jobs[first.ID].active() {
		t.Fatal("failed write changed the in-memory reservation")
	}
	if err := h.records.db.Close(); err != nil {
		t.Fatal(err)
	}
	// Reopen with the same keys and database, then advance only the test clock.
	fresh := newHub(h.dir)
	if err := openRecords(t.Context(), fresh, dsn); err != nil {
		t.Fatal(err)
	}
	defer fresh.records.db.Close()
	q = fresh.schedule
	if len(q.jobs) != len(h.schedule.jobs) || q.jobs[first.ID].Lease != first.Lease {
		t.Fatal("lost acknowledged work on restart")
	}
	if err := q.sweep(t.Context(), expired); err != nil {
		t.Fatal(err)
	}
	wait := q.jobs[first.ID]
	if wait.Status != "waiting" || wait.Failures != 1 || wait.RetryAt.Before(expired.Add(15*time.Second)) {
		t.Fatal("missing recovery delay")
	}
	if err := q.sweep(t.Context(), expired.Add(2*time.Second)); err != nil || q.jobs[first.ID].Version != wait.Version {
		t.Fatal("duplicate retry")
	}
	apiCheck(t, fresh, "poll", key, state, 200)
	fresh.machines[state.ID].seen = wait.RetryAt
	second, err := fresh.claim(t.Context(), state.ID, nil, wait.RetryAt)
	if err != nil || second == nil || second.ID != first.ID || second.Lease == first.Lease {
		t.Fatal("lost retry after restart", err)
	}
	pullFixture(t, fresh, key, workPoll{Active: []workReport{{ID: first.ID, Lease: first.Lease, Outcome: "succeeded"}}})
	if q.jobs[first.ID].Lease != second.Lease || !q.jobs[first.ID].active() {
		t.Fatal("old result replaced a new lease")
	}
}
