package relay

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Only allow-listed classifications and bounded delays leave the Runner.
// Never retain a provider error message, which can include prompts or URLs.
var (
	modelUnavailable = errors.New("The selected model is unavailable for this account.")
	providerBusy     = errors.New("The provider is temporarily unavailable.")
	invalidReply     = errors.New("The provider returned an invalid response.")
	expiredSession   = regexp.MustCompile(`(?i)\b(invalid_grant|token[_ -]expired|expired[_ -](access[_ -])?token|(?:session|oauth token|access token|refresh token) (?:has )?(?:expired|revoked)|reauthentication required|login required|invalid[_ -]token)\b`)
	rejectedModel    = regexp.MustCompile(`(?i)\b(model[_ -](?:not[_ -]found|unavailable|not[_ -]supported)|unsupported model|unknown model|does not have access to (?:the )?model|model .{0,96} (?:does not exist|is not available|is not supported))\b`)
	busyService      = regexp.MustCompile(`(?i)(?:\b(?:http|status|code|error)\D{0,8}(?:502|503|504|529)\b|overloaded_error|service unavailable|connection reset by peer|temporary failure in name resolution|econnreset|etimedout)`)
	retryHint        = regexp.MustCompile(`(?i)\b(?:retry[-_ ]after(?:_seconds)?|retry in|try again in|retrydelay)["' :=\t]+([0-9]{1,8})\s*(milliseconds?|ms|seconds?|s|minutes?|min|m|hours?|h)?\b`)
)

type retryFault struct {
	cause   error
	seconds int
}

func (e retryFault) Error() string { return e.cause.Error() }
func (e retryFault) Unwrap() error { return e.cause }

func classified(raw []byte, otherwise error) error {
	data := ansiColor.ReplaceAll(raw, nil)
	var cause error
	switch {
	case authPattern.Match(data) || expiredSession.Match(data):
		return loginFailed
	case quotaPattern.Match(data):
		cause = quota
	case rejectedModel.Match(data):
		return modelUnavailable
	case busyService.Match(data):
		cause = providerBusy
	default:
		return otherwise
	}
	if m := retryHint.FindSubmatch(data); len(m) > 0 {
		n, _ := strconv.ParseInt(string(m[1]), 10, 64)
		switch strings.ToLower(string(m[2])) {
		case "milliseconds", "millisecond", "ms":
			n = (n + 999) / 1000
		case "minutes", "minute", "min", "m":
			n *= 60
		case "hours", "hour", "h":
			n *= 3600
		}
		if n > 0 {
			return retryFault{cause, int(min(n, int64(24*time.Hour/time.Second)))}
		}
	}
	return cause
}
func providerFailureKind(err error) string {
	switch {
	case errors.Is(err, loginFailed):
		return "login-required"
	case errors.Is(err, quota):
		return "quota"
	case errors.Is(err, modelUnavailable):
		return "model-unavailable"
	case errors.Is(err, providerBusy):
		return "provider-busy"
	case errors.Is(err, invalidReply):
		return "invalid-response"
	}
	return ""
}

// An old worker may omit the profile. Accept that only for an unambiguous engine.
func (j dispatchJob) assignedProvider(v workReport) bool {
	if !knownTool(v.Provider) {
		return false
	}
	if v.Model != "" {
		return j.Assigned[v.Model].Engine == v.Provider
	}
	count := 0
	for _, profile := range j.Assigned {
		if profile.Engine == v.Provider {
			count++
		}
	}
	return count == 1
}
