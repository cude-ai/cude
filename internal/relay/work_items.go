package relay

// WorkSpec is optional on format 2 boards. A missing spec is an original
// feature. Never materialize defaults in a signed scope or its history.
type WorkSpec struct {
	Kind      string
	Related   string     `json:",omitempty"`
	Blocking  bool       `json:",omitempty"`
	DependsOn []string   `json:",omitempty"`
	Bug       *BugReport `json:",omitempty"`
}

type BugReport struct {
	Severity, Reproduction                                    string
	Version, Environment, Repository, Reference               string `json:",omitempty"`
	Steps, Expected, Actual, Evidence, Cause, Fix, Regression string `json:",omitempty"`
}

func (d FeatureDraft) kind() string {
	if d.Work == nil {
		return "feature"
	}
	return d.Work.Kind
}
