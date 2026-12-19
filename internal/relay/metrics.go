package relay

import (
	"context"
	"time"
)

// Summaries cover successive observed revisions. The first board is a baseline.
// Do not infer durations from work already in progress or from import time.
type workCount struct{ Total, Completed, Discovered int }
type projectMetrics struct {
	WorkItems                                map[string]workCount `json:",omitempty"`
	First, Last                              int64
	From, To                                 time.Time
	Reviews, Merges, TimedMerges, Runs       int
	ReviewSeconds, MergeSeconds, Utilization *float64
	Reopened, Failed                         *int
}
type metricWindow struct {
	projectMetrics
	tasks                     map[string]string
	review                    map[string]time.Time
	checks                    map[[2]string]bool
	requests                  map[string]time.Time
	merged                    map[string]bool
	reviewSum, mergeSum, busy time.Duration
	lastFinish                time.Time
	missingRun                bool
}

func (m *metricWindow) observe(entry recordEntry, b board) error {
	at := entry.At
	first := m.Last == 0
	if first {
		m.First = entry.Revision
		m.From = at
		m.tasks = map[string]string{}
		m.review = map[string]time.Time{}
		m.requests = map[string]time.Time{}
		m.merged = map[string]bool{}
		m.checks = map[[2]string]bool{}
	} else {
		if at.Before(m.To) || entry.Revision != m.Last+1 {
			return recordInvalid
		}
		if m.Reopened == nil {
			m.Reopened = new(int)
			m.Failed = new(int)
		}
		if c := entry.Change; c.Operation == "runChecks" && len(b.Plan.Verifications) > 0 && b.Plan.Verifications[0].Status == "failed" {
			*m.Failed++
		}
		if c := entry.Change; c.Operation == "task" || c.Operation == "runChecks" {
			if c.Generation <= 0 || c.StartedAt == nil || c.FinishedAt == nil || c.FinishedAt.Before(*c.StartedAt) || c.StartedAt.After(at) {
				m.missingRun = true
			} else {
				// Postgres records the revision at transaction start and finishes the
				// lease inside that transaction. Clip both ends to the observation window.
				start, end := *c.StartedAt, *c.FinishedAt
				if start.Before(m.From) {
					start = m.From
				}
				if start.Before(m.lastFinish) {
					start = m.lastFinish
				}
				if end.After(at) {
					end = at
				}
				if end.After(start) {
					m.busy += end.Sub(start)
					m.lastFinish = end
				}
				m.Runs++
			}
		}
	}
	m.Last, m.To = entry.Revision, at
	for _, t := range b.Tasks {
		prev := m.tasks[t.ID]
		if !first && prev != t.Status {
			if t.Status == "review" {
				m.review[t.ID] = at
			}
			if prev == "review" {
				if start, ok := m.review[t.ID]; ok && (t.Status == "accepted" || t.Status == "rejected") {
					m.reviewSum += at.Sub(start)
					m.Reviews++
				}
				delete(m.review, t.ID)
			}
			if prev == "accepted" || prev == "review" && (t.Status == "rejected" || t.Status == "backlog") {
				*m.Reopened++
			}
		}
		if c := t.Check; c != nil && c.Status == "fail" && c.Revision != "" && c.Revision == t.revision() {
			key := [2]string{t.ID, c.Revision}
			if !first && !m.checks[key] {
				*m.Failed++
			}
			m.checks[key] = true
		}
		m.tasks[t.ID] = t.Status
	}
	m.WorkItems = nil
	for _, f := range b.Plan.Features {
		if m.WorkItems == nil {
			m.WorkItems = map[string]workCount{}
		}
		count := m.WorkItems[f.kind()]
		count.Total++
		if f.Confirmed {
			count.Completed++
		}
		if f.FindingID != "" {
			count.Discovered++
		}
		m.WorkItems[f.kind()] = count
		for i, c := range f.Changes {
			k := c.key()
			if m.merged[k] {
				continue
			}
			if _, ok := m.requests[k]; !ok {
				var start time.Time
				if !first {
					start = at
				}
				m.requests[k] = start
			}
			if i >= len(f.Evidence) || !f.Evidence[i].valid() {
				continue
			}
			m.merged[k] = true
			if first {
				continue
			}
			m.Merges++
			if start := m.requests[k]; !start.IsZero() && start.Before(at) {
				m.mergeSum += at.Sub(start)
				m.TimedMerges++
			}
		}
	}
	return nil
}
func meanSeconds(total time.Duration, n int) *float64 {
	if n == 0 {
		return nil
	}
	v := total.Seconds() / float64(n)
	return &v
}
func (m *metricWindow) result() projectMetrics {
	r := m.projectMetrics
	r.ReviewSeconds = meanSeconds(m.reviewSum, m.Reviews)
	r.MergeSeconds = meanSeconds(m.mergeSum, m.TimedMerges)
	if span := m.To.Sub(m.From); span > 0 && m.Runs > 0 && !m.missingRun {
		value := 100 * m.busy.Seconds() / span.Seconds()
		r.Utilization = &value
	}
	return r
}

func (s *recordStore) metrics(ctx context.Context, head recordHead) (projectMetrics, error) {
	var w metricWindow
	page, err := s.page(ctx, head, 0)
	if err != nil || len(page.Entries) == 0 || page.Entries[0].Revision != head.Revision {
		return projectMetrics{}, recordUnavailable
	}
	for i := len(page.Entries) - 1; i >= 0; i-- {
		e := page.Entries[i]
		head.Revision = e.Revision
		snap, err := s.snapshotFrom(ctx, s.db, head)
		if err != nil || snap.Board.Plan == nil || digest(encoded(snap.Board)) != e.Checksum || w.observe(e, snap.Board) != nil {
			return projectMetrics{}, recordUnavailable
		}
	}
	return w.result(), nil
}
