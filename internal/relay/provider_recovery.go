package relay

import (
	"maps"
	"time"
)

// Temporary provider failures have a separate budget from review revisions,
// infrastructure retries and administrator decisions.
const maxProviderRecoveries = 3

func recoverableProvider(kind string) bool {
	switch kind {
	case "login-required", "quota", "provider-busy", "model-unavailable":
		return true
	}
	return false
}
func modelCooldown(group, profile string) string { return "model/" + group + "/" + profile }
func cliCooldown(runner, engine string) string   { return "cli/" + runner + "/" + engine }
func (j *dispatchJob) providerWait(v workReport, group string, now time.Time) {
	attempt := &j.Attempts[len(j.Attempts)-1]
	if v.Model == "" {
		for id, m := range j.Assigned {
			if m.Engine == v.Provider {
				v.Model = id
			}
		}
	}
	attempt.Provider, attempt.Profile, attempt.Fault = v.Provider, v.Model, v.Outcome
	reason := "Subscription quota reached. Waiting for an eligible model"
	if v.Outcome == "login-required" {
		j.LoginBlocks = maps.Clone(j.LoginBlocks)
		if j.LoginBlocks == nil {
			j.LoginBlocks = map[string]string{}
		}
		j.LoginBlocks[j.Runner+"/"+v.Provider] = j.AuthAt[v.Provider]
		reason = "Sign in and verify the affected Runner session"
	} else {
		key, wait := group, 5*time.Minute
		switch v.Outcome {
		case "provider-busy":
			key, wait = cliCooldown(j.Runner, v.Provider), time.Minute
			reason = "Provider unavailable. Waiting for another connection"
		case "model-unavailable":
			key, wait = modelCooldown(group, v.Model), 30*time.Minute
			reason = "Model unavailable. Check the profile and account access"
		}
		if v.RetrySeconds > 0 && v.Outcome != "model-unavailable" {
			wait = time.Duration(min(max(v.RetrySeconds, 5), 86400)) * time.Second
			attempt.ReportedDelay = true
		}
		j.Cooldown = maps.Clone(j.Cooldown)
		if j.Cooldown == nil {
			j.Cooldown = map[string]time.Time{}
		}
		until := now.Add(wait)
		if j.Cooldown[key].After(until) {
			until = j.Cooldown[key]
		}
		j.Cooldown[key] = until
		attempt.RetryUntil = &until
	}
	attempt.Events = append(attempt.Events, modelEvent{At: now, Runner: j.Runner, Provider: v.Provider, Model: v.Model, Group: group, Result: v.Outcome, Until: attempt.RetryUntil, Reported: attempt.ReportedDelay})
	if j.Kind == "runChecks" || j.Hooks && j.Kind != "task" {
		j.finish("failed", "Inspect external effects before retrying")
	} else if j.ProviderRecoveries >= maxProviderRecoveries {
		j.finish("failed", "Provider recovery limit reached. Check the connection before retrying")
	} else {
		j.ProviderRecoveries++
		j.finish("waiting", reason)
	}
}
