package relay

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"slices"
	"strings"
)

func jobsCLI(args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("jobs", flag.ContinueOnError)
	req := scheduleRequest{}
	base := flags.String("hub", "http://127.0.0.1:7341", "Hub origin. Supply the private dashboard key on stdin")
	flags.StringVar(&req.Op, "op", "list", "list, start, cancel, retry, priority, pause, resume, drain or enable")
	flags.StringVar(&req.ID, "id", "", "job or Runner ID")
	flags.StringVar(&req.Priority, "priority", "", "P1, P2 or P3")
	flags.Int64Var(&req.Version, "version", 0, "job or scheduler revision")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || !validHubURL(*base) || !slices.Contains([]string{"list", "start", "cancel", "retry", "priority", "pause", "resume", "drain", "enable"}, req.Op) {
		return errToolFields
	}
	raw, err := io.ReadAll(io.LimitReader(in, 128))
	key := strings.TrimSpace(string(raw))
	if err != nil || !hashPattern.MatchString(key) {
		return errors.New("pass the dashboard key on standard input")
	}
	var view jobsView
	if err := post(context.Background(), *base, "jobs", key, req, &view); err != nil {
		return err
	}
	view.Policy = nil
	return json.NewEncoder(out).Encode(view)
}

type jobQuery struct {
	ID string `json:"id"`
}
type jobControl struct {
	ID       string `json:"id"`
	Version  int64  `json:"version"`
	Priority string `json:"priority,omitempty"`
}

func (t mcpTools) addJobTools() {
	get := func(ctx context.Context, req scheduleRequest) (jobsView, error) {
		r, e := t.dispatch(ctx, "jobs", req)
		var view jobsView
		if e != nil {
			return view, e
		}
		if json.Unmarshal(r.Bytes(), &view) != nil {
			return view, recordUnavailable
		}
		view.Policy = nil
		return view, nil
	}
	for _, name := range []string{"jobs", "queue", "blocked_jobs", "runner_capacity", "scheduling_status", "notifications"} {
		tool(t, name, "Read current Hub "+strings.ReplaceAll(name, "_", " ")+". No raw output or provider credentials.", true, func(ctx context.Context, _ noInput) (any, error) {
			v, e := get(ctx, scheduleRequest{})
			if e != nil {
				return nil, e
			}
			switch name {
			case "runner_capacity":
				return fields{"runners": v.Capacity, "subscriptions": v.Pools}, nil
			case "scheduling_status":
				return fields{"paused": v.Paused, "version": v.Version}, nil
			case "notifications":
				return fields{"notices": v.Notices, "muted": v.Muted}, nil
			case "queue":
				v.Jobs = slices.DeleteFunc(v.Jobs, func(j jobSummary) bool { return j.Status != "queued" && j.Status != "waiting" })
			case "blocked_jobs":
				v.Jobs = slices.DeleteFunc(v.Jobs, func(j jobSummary) bool {
					return !slices.Contains([]string{"held", "waiting", "failed", "stale"}, j.Status)
				})
			}
			return fields{"jobs": v.Jobs}, nil
		})
	}
	for _, name := range []string{"job", "job_attempts", "job_dependencies"} {
		tool(t, name, "Read "+strings.ReplaceAll(name, "_", " ")+" by job ID.", true, func(ctx context.Context, in jobQuery) (any, error) {
			v, e := get(ctx, scheduleRequest{})
			if e != nil {
				return nil, e
			}
			for _, j := range v.Jobs {
				if j.ID == in.ID {
					if name == "job_dependencies" {
						return fields{"tasks": j.Dependencies}, nil
					}
					if name == "job_attempts" {
						return fields{"attempts": j.Attempts}, nil
					}
					return j, nil
				}
			}
			return nil, absent
		})
	}
	if t.scope == "read" {
		return
	}
	for name, op := range map[string]string{"cancel_job": "cancel", "retry_job": "retry", "start_job": "start", "change_job_priority": "priority", "read_notification": "read", "pause_scheduling": "pause", "resume_scheduling": "resume", "drain_runner": "drain", "enable_runner": "enable"} {
		if t.scope != "manage" && slices.Contains([]string{"pause", "resume", "drain", "enable"}, op) {
			continue
		}
		tool(t, name, "Request "+strings.ReplaceAll(name, "_", " ")+". Use current job version, or scheduling version for administration. Empty ID for pause and resume. Starting or retrying work may consume model quota.", false, func(ctx context.Context, in jobControl) (any, error) {
			_, err := get(ctx, scheduleRequest{Op: op, ID: in.ID, Version: in.Version, Priority: in.Priority})
			if err != nil {
				return nil, err
			}
			return fields{"accepted": true}, nil
		})
	}
}
