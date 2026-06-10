package sessionrt

// StoreValidationOptions is the subset of query options
// ValidateSessionStoreOptions inspects. It mirrors the Python validator's read
// of ClaudeAgentOptions without importing the full options surface (which lives
// in a different bounded context).
type StoreValidationOptions struct {
	// Store is the configured Store, or nil when none is set.
	Store Store
	// ContinueConversation maps to options.continue_conversation.
	ContinueConversation bool
	// Resume is the explicit resume session id, nil when unset.
	Resume *string
	// EnableFileCheckpointing maps to options.enable_file_checkpointing.
	EnableFileCheckpointing bool
}

// ValidateSessionStoreOptions reports an error for invalid session_store option
// combinations so misconfiguration fails fast before subprocess spawn. It
// returns nil when no store is configured or the combination is valid.
//
// continue_conversation with a store requires the store to be a ListableStore,
// unless an explicit resume value is set (resume wins over continue, so
// ListSessions is provably never called). A store cannot be combined with
// file checkpointing.
func ValidateSessionStoreOptions(options StoreValidationOptions) error {
	if options.Store == nil {
		return nil
	}

	if options.ContinueConversation && options.Resume == nil {
		if _, ok := options.Store.(ListableStore); !ok {
			return &ValidationError{Msg: "continue_conversation with session_store " +
				"requires the store to implement list_sessions()"}
		}
	}

	if options.EnableFileCheckpointing {
		return &ValidationError{Msg: "session_store cannot be combined with " +
			"enable_file_checkpointing (checkpoints are local-disk only and would " +
			"diverge from the mirrored transcript)"}
	}

	return nil
}
