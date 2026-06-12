package config

// EffortLevel guides how much effort Claude puts into its response (works with
// adaptive thinking). Values are the exact wire literals; "" means unset.
type EffortLevel = string

// Thinking effort-level values.
const (
	EffortLow       EffortLevel = "low"
	EffortMedium    EffortLevel = "medium"
	EffortHigh      EffortLevel = "high"
	EffortXHigh     EffortLevel = "xhigh"
	EffortMax       EffortLevel = "max"
	EffortUltracode EffortLevel = "ultracode"
)

// ThinkingDisplay controls whether thinking text is summarized or omitted.
// Values are the exact wire literals; "" means unset (CLI default).
type ThinkingDisplay = string

// Thinking display-mode values.
const (
	ThinkingDisplaySummarized ThinkingDisplay = "summarized"
	ThinkingDisplayOmitted    ThinkingDisplay = "omitted"
)

// ThinkingConfig is the sealed union for Options.Thinking, mirroring Python's
// ThinkingConfigAdaptive | ThinkingConfigEnabled | ThinkingConfigDisabled.
// Consume via a type switch on the concrete pointer types. When set, it takes
// precedence over the deprecated Options.MaxThinkingTokens.
type ThinkingConfig interface{ isThinkingConfig() }

// ThinkingConfigAdaptive lets Claude decide when and how much to think. It
// renders --thinking adaptive (plus --thinking-display when Display is set).
type ThinkingConfigAdaptive struct {
	// Display optionally sets --thinking-display ("summarized" / "omitted").
	Display ThinkingDisplay
}

// ThinkingConfigEnabled sets a fixed thinking-token budget. It renders
// --max-thinking-tokens <BudgetTokens> (plus --thinking-display when set).
type ThinkingConfigEnabled struct {
	// BudgetTokens is the fixed thinking-token budget.
	BudgetTokens int
	// Display optionally sets --thinking-display ("summarized" / "omitted").
	Display ThinkingDisplay
}

// ThinkingConfigDisabled turns off extended thinking. It renders
// --thinking disabled.
type ThinkingConfigDisabled struct{}

func (*ThinkingConfigAdaptive) isThinkingConfig() {}
func (*ThinkingConfigEnabled) isThinkingConfig()  {}
func (*ThinkingConfigDisabled) isThinkingConfig() {}
