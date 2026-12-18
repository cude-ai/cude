package relay

// The Hub owner enters as localAdmin. Organization administrators never
// acquire the owner's installation-wide directory authority via this policy.
func (a Actor) mayConfigure() bool { return a.Role == adminRole }

func (a Actor) permitsRoute(path string) bool {
	if a.mayConfigure() {
		return true
	}
	if a.Role != memberRole {
		return false
	}
	switch path {
	case "/api/settings", "/api/subscriptions", "/api/code", "/api/revoke":
		return false
	}
	return true
}

func (a Actor) permitsAction(op string) bool {
	if a.mayConfigure() {
		return true
	}
	if a.Role != memberRole {
		return false
	}
	switch op {
	case "resolveBlock", "decidePlan", "approvePlan", "saveProfile", "branching", "mergeAuthority", "knowledge", "authorizeMerge", "acceptance", "confirmFeature", "verification", "installCLI", "updateCLI", "removeCLI":
		return false
	}
	return true
}
