package relay

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

var diagnosticsUnavailable = errors.New("Cannot read Hub diagnostics. Check the Hub process and organization ID.")

func hubDiagnostics(org string, out io.Writer) error {
	if org != defaultOrganization && !organizationID.MatchString(org) {
		return diagnosticsUnavailable
	}
	key, err := readProtected(containerKey)
	if err != nil || !hashPattern.Match(key) {
		return diagnosticsUnavailable
	}
	// The dashboard key stays inside the running Hub container. Never follow
	// redirects, consult proxy variables or accept a caller-provided origin.
	tr := &http.Transport{Proxy: nil, DisableKeepAlives: true}
	return readHubDiagnostics(org, string(key), tr, out)
}

func readHubDiagnostics(org, key string, tr http.RoundTripper, out io.Writer) error {
	client := http.Client{Timeout: 4 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	endpoint := "http://127.0.0.1:7341" + (organization{ID: org}).prefix() + "/api/operations"
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader("{}"))
	if err != nil {
		return diagnosticsUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("X-Cude-Organization", org)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return diagnosticsUnavailable
	}
	defer resp.Body.Close()
	var report operationalSnapshot
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&report) != nil || report.Observed.IsZero() || report.Version != version {
		return diagnosticsUnavailable
	}
	return json.NewEncoder(out).Encode(report)
}
