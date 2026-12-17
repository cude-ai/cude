package contracts

import _ "embed"

//go:embed agent-defaults.json
var DefaultSpecs []byte

//go:embed workflow-templates.json
var WorkflowTemplates []byte
