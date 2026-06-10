package config

import (
	"sort"
	"strconv"

	"github.com/chai-rs/go-claude/hook"
)

// RegisteredHook pairs a generated callback ID with the HookCallback the
// control engine must invoke when the CLI sends a hook_callback control request
// carrying that ID. The order matches the order the IDs were assigned in the
// initialize payload.
type RegisteredHook struct {
	// CallbackID is the "hook_<n>" identifier referenced by hookCallbackIds.
	CallbackID string
	// Callback is the user callback to run for this ID.
	Callback hook.Callback
}

// InitializePayload builds the initialize control-request payload map and the
// table of registered hook callbacks, mirroring Python's Query.initialize()
// request construction. It assigns sequential "hook_<n>" callback IDs (n
// starting at 0) across the hooks in event-name order, then matcher order, then
// callback order, and records each (id, callback) in the returned slice so the
// caller can route hook_callback requests.
//
// The payload always carries subtype:"initialize" and hooks (null when empty).
// agents is added when Agents is non-empty, excludeDynamicSections when a
// preset system prompt sets it, and skills only when Skills is an explicit list
// ("all" and unset are equivalent at the wire level, so they are omitted).
func (o *Options) InitializePayload() (map[string]any, []RegisteredHook) {
	var registered []RegisteredHook

	next := 0
	hooksConfig := o.buildHooksConfig(&next, &registered)

	var hooksField any
	if len(hooksConfig) > 0 {
		hooksField = hooksConfig
	}

	payload := map[string]any{
		"subtype": "initialize",
		"hooks":   hooksField,
	}

	if len(o.Agents) > 0 {
		agents := make(map[string]any, len(o.Agents))
		for name, def := range o.Agents {
			agents[name] = def.toWire()
		}

		payload["agents"] = agents
	}

	if eds := o.excludeDynamicSections(); eds != nil {
		payload["excludeDynamicSections"] = *eds
	}

	if o.Skills.IsSet() && !o.Skills.IsAll() {
		payload["skills"] = o.Skills.Names()
	}

	return payload, registered
}

// buildHooksConfig renders the hooks section of the initialize payload, mutating
// next (the callback-ID counter) and appending to registered. Event keys are
// sorted for deterministic ID assignment; per-event matcher and per-matcher hook
// order is preserved.
func (o *Options) buildHooksConfig(
	next *int,
	registered *[]RegisteredHook,
) map[string]any {
	if len(o.Hooks) == 0 {
		return nil
	}

	events := make([]string, 0, len(o.Hooks))
	for event := range o.Hooks {
		events = append(events, string(event))
	}

	sort.Strings(events)

	config := map[string]any{}

	for _, event := range events {
		matchers := o.Hooks[hook.Event(event)]
		if len(matchers) == 0 {
			continue
		}

		entries := make([]map[string]any, 0, len(matchers))
		for _, matcher := range matchers {
			entries = append(entries, matcherToWire(matcher, next, registered))
		}

		config[event] = entries
	}

	return config
}

// matcherToWire renders one HookMatcher into its initialize-payload entry,
// assigning a callback ID per hook and recording the registration. The "matcher"
// key is always present (null when nil); "timeout" is added only when set,
// rendered in fractional seconds so sub-second durations survive the wire.
func matcherToWire(
	matcher hook.Matcher,
	next *int,
	registered *[]RegisteredHook,
) map[string]any {
	callbackIDs := make([]string, 0, len(matcher.Hooks))
	for _, cb := range matcher.Hooks {
		id := "hook_" + strconv.Itoa(*next)
		*next++

		callbackIDs = append(callbackIDs, id)
		*registered = append(*registered, RegisteredHook{CallbackID: id, Callback: cb})
	}

	entry := map[string]any{
		"hookCallbackIds": callbackIDs,
	}
	if matcher.Matcher != nil {
		entry["matcher"] = *matcher.Matcher
	} else {
		entry["matcher"] = nil
	}

	if matcher.Timeout != nil {
		entry["timeout"] = matcher.Timeout.Seconds()
	}

	return entry
}

// excludeDynamicSections extracts the preset system prompt's
// ExcludeDynamicSections flag for the initialize payload, returning nil when the
// system prompt is not a preset or the flag is unset.
func (o *Options) excludeDynamicSections() *bool {
	preset, ok := o.SystemPrompt.(*SystemPromptPreset)
	if !ok {
		return nil
	}

	return preset.ExcludeDynamicSections
}
