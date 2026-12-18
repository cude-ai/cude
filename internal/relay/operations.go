package relay

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"time"
)

// Deliberately exclude identifiers, free text, machine state, provider data and
// raw errors. The same snapshot is suitable for the local CLI and the Hub UI.
type operationalSnapshot struct {
	serviceHealth
	Version                              string
	Observed                             time.Time
	UptimeSeconds                        int64
	Ready, Scheduling, Paused            bool
	Registered, Online, Draining, Syncing int
	Slots, Reserved, Available, Stranded  int
	Queued, Waiting, Held, Retrying       int
	Active, Expired, Prerequisites        int
	OldestSeconds, WaitP95Seconds         int64
	Samples, Completed, Failed, Stale     int
	Findings                             []string
}

func (h *hub) operationsHTTP(w http.ResponseWriter, r *http.Request, d *json.Decoder, actor Actor) {
	if !actor.mayConfigure() || !h.access.current(actor) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var req *struct{}
	if d.Decode(&req) != nil || req == nil || d.Decode(&req) != io.EOF {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	services := h.checkServices(r.Context())
	if r.Context().Err() != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	// Keep dependency checks and response writes out of the scheduler lock.
	h.mu.Lock()
	view := h.operationalView(services, time.Now().UTC())
	h.mu.Unlock()
	if !h.access.current(actor) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	json.NewEncoder(w).Encode(view)
}

func (h *hub) operationalView(services serviceHealth, now time.Time) operationalSnapshot {
	q := h.schedule
	v := operationalSnapshot{
		serviceHealth: services, Ready: services.ready(), Version: version,
		Observed: now, UptimeSeconds: max(0, int64(now.Sub(h.started).Seconds())),
		Scheduling: q != nil, Registered: len(h.machines), Findings: []string{},
	}
	used := make(map[string]int)
	if q != nil {
		v.Paused = q.policy.Paused
		v.countJobs(q.jobs, used, now)
	}
	for id, m := range h.machines {
		if m.seen.IsZero() || now.Sub(m.seen) >= 12*time.Second {
			continue
		}
		v.Online++
		if q == nil {
			continue
		}
		drain := q.policy.Runners[id].Drain
		syncing := m.RecordProblem != "" || m.fetch != ""
		if drain {
			v.Draining++
		}
		if syncing {
			v.Syncing++
		}
		slots := m.State.Slots
		if slots < 1 || slots > 64 {
			continue
		}
		v.Slots += slots
		v.Reserved += min(used[id], slots)
		if !drain && !syncing && m.State.Busy == "" && m.next == nil && !v.Paused && v.Ready {
			v.Available += max(0, slots-used[id])
		}
	}
	v.Stranded = v.Active - v.Reserved
	v.classify()
	return v
}

// Use first assignment, not the most recent retry. The window includes jobs
// first assigned in the past hour even if they are still active.
func (v *operationalSnapshot) countJobs(jobs map[string]dispatchJob, used map[string]int, now time.Time) {
	var waits []int64
	window := now.Add(-time.Hour)
	for _, j := range jobs {
		if len(j.Attempts) > 0 {
			at := j.Attempts[0].Start
			if !at.Before(window) && !at.After(now) && !j.Created.IsZero() && !at.Before(j.Created) {
				waits = append(waits, int64(at.Sub(j.Created).Seconds()))
			}
		}
		switch {
		case j.active():
			used[j.Runner]++
			v.Active++
			if !now.Before(j.Until) {
				v.Expired++
			}
		case j.terminal():
			if !j.Updated.Before(window) && !j.Updated.After(now) {
				switch j.Status {
				case "completed":
					v.Completed++
				case "failed":
					v.Failed++
				case "stale":
					v.Stale++
				}
			}
		case j.Status == "held":
			v.Held++
		case j.RetryAt.After(now):
			v.Retrying++
		case j.Status == "waiting" && j.Reason == "Waiting for approved prerequisites":
			v.Prerequisites++
		default:
			if j.Status == "waiting" {
				v.Waiting++
			} else {
				v.Queued++
			}
			if !j.Created.IsZero() {
				v.OldestSeconds = max(v.OldestSeconds, int64(now.Sub(j.Created).Seconds()))
			}
		}
	}
	v.Samples = len(waits)
	if len(waits) > 0 {
		slices.Sort(waits)
		v.WaitP95Seconds = waits[(95*len(waits)-1)/100]
	}
}

func (v *operationalSnapshot) classify() {
	add := func(when bool, code string) {
		if when {
			v.Findings = append(v.Findings, code)
		}
	}
	add(!v.Identity, "identity")
	add(!v.Registry, "registry")
	add(v.Database == "unavailable", "database")
	add(v.Expired > 0, "expired")
	add(v.Stranded > 0, "stranded")
	add(v.Syncing > 0, "sync")
	add(v.Registered > v.Online, "offline")
	add(v.Paused, "paused")
	demand := v.Queued + v.Waiting
	add(v.Ready && !v.Paused && demand > 0 && v.Available == 0, "capacity")
	add(v.OldestSeconds >= 300, "backlog")
	add(v.Failed+v.Stale > 0, "outcomes")
}
