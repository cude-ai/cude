package relay

import (
	"errors"
	"strings"
	"testing"
)

func TestProviderClassification(t *testing.T) {
	for _, tc := range []struct {
		raw, kind string
		delay     int
	}{
		{"invalid_grant expired token", "login-required", 0},
		{"HTTP 401 and status 429", "login-required", 0},
		{"status: 429 Retry-After: 65", "quota", 65},
		{"RESOURCE_EXHAUSTED try again in 9 minutes", "quota", 540},
		{"model_not_found", "model-unavailable", 0},
		{"HTTP 503 Retry-After: 2000ms", "provider-busy", 2},
		{"overloaded_error retry in 80h", "provider-busy", 86400},
		{"unexpected text", "invalid-response", 0},
	} {
		e := classified([]byte(tc.raw+" PRIVATE_MARKER"), invalidReply)
		var hint retryFault
		errors.As(e, &hint)
		if executionOutcome(t.Context(), e) != tc.kind || hint.seconds != tc.delay || strings.Contains(e.Error(), "PRIVATE_MARKER") {
			t.Fatal(tc, e, hint.seconds)
		}
	}
	_, err := openCodeText([]byte(`{"type":"error","error":{"code":"model_not_found"}}`))
	if !errors.Is(err, modelUnavailable) {
		t.Fatal(err)
	}
}
