package relay

import (
	"encoding/json"
	"testing"
)

func TestLegacyWorkScope(t *testing.T) {
	const raw = `{"Title":"Original","Criteria":"Preserve approvals","Priority":"P2","TaskIDs":null,"Changes":null,"ID":"original","Revision":1,"Evidence":null,"Confirmed":false}`
	var f Feature
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(f)
	if string(out) != raw || f.kind() != "feature" {
		t.Fatal(string(out))
	}
}
