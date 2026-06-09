package permission

// UpdateType discriminates the kinds of permission mutation.
type UpdateType = string

// Permission update-type values.
const (
	UpdateAddRules          UpdateType = "addRules"
	UpdateReplaceRules      UpdateType = "replaceRules"
	UpdateRemoveRules       UpdateType = "removeRules"
	UpdateSetMode           UpdateType = "setMode"
	UpdateAddDirectories    UpdateType = "addDirectories"
	UpdateRemoveDirectories UpdateType = "removeDirectories"
)

// UpdateDestination is where a permission update is persisted.
type UpdateDestination = string

// Permission update-destination values.
const (
	DestUserSettings    UpdateDestination = "userSettings"
	DestProjectSettings UpdateDestination = "projectSettings"
	DestLocalSettings   UpdateDestination = "localSettings"
	DestSession         UpdateDestination = "session"
)

// RuleValue names a tool and an optional rule-content matcher.
type RuleValue struct {
	ToolName    string
	RuleContent *string
}

// ToDict renders the rule into its control-protocol map form.
func (r RuleValue) ToDict() map[string]any {
	m := map[string]any{"toolName": r.ToolName}
	if r.RuleContent != nil {
		m["ruleContent"] = *r.RuleContent
	}

	return m
}

// Update is a tagged permission mutation. Only the fields relevant to
// its Type are emitted by ToDict, matching the TypeScript control protocol.
type Update struct {
	Type        UpdateType
	Rules       []RuleValue
	Behavior    Behavior
	Mode        Mode
	Directories []string
	Destination UpdateDestination
}

// ToDict renders the update into the control-protocol map the CLI accepts.
func (p Update) ToDict() map[string]any {
	m := map[string]any{"type": p.Type}
	if p.Destination != "" {
		m["destination"] = p.Destination
	}

	switch p.Type {
	case UpdateAddRules, UpdateReplaceRules, UpdateRemoveRules:
		rules := make([]map[string]any, 0, len(p.Rules))
		for _, r := range p.Rules {
			rules = append(rules, r.ToDict())
		}

		m["rules"] = rules
		if p.Behavior != "" {
			m["behavior"] = p.Behavior
		}
	case UpdateSetMode:
		if p.Mode != "" {
			m["mode"] = p.Mode
		}
	case UpdateAddDirectories, UpdateRemoveDirectories:
		m["directories"] = p.Directories
	}

	return m
}
