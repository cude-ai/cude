package relay

import (
	"fmt"
)

// Resolve project references against the current organization grant at each step.
func forProject(items []Source, keys []string) []Source {
	indexed := map[string]Source{}
	for _, s := range items {
		indexed[s.Key] = s
	}
	var chosen []Source
	for _, k := range keys {
		if s, ok := indexed[k]; ok {
			chosen = append(chosen, s)
			delete(indexed, k)
		}
	}
	return chosen
}

func integrationPlan(sources []Source) *Plan {
	inv := &Snapshot{Tools: []string{}}
	repos := 0
	keys := []string{}
	for _, s := range sources {
		keys = append(keys, s.Key)
		if developmentProvider(s.Provider) {
			repos++
		} else if s.Provider != "figma" {
			inv.Cloud = true
		}

		inv.Findings = append(inv.Findings, Finding{s.Provider, "read", s.Group + "/" + s.Name})
	}
	inv.Multi = repos > 1
	p := &Plan{ResourceKeys: keys, ID: token(8), Kind: "connected", Title: "Connected project", Reason: fmt.Sprintf("Based on %d selected resources. Only metadata was read. Repository contents have not been inspected.", len(sources)), Evidence: inv}
	p.recommendDefault(inv.Multi || inv.Cloud)
	return p
}
