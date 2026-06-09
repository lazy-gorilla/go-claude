package config

// SdkPluginConfig loads a plugin for the session. Only local plugins are
// supported, matching the Python SDK (type must be "local"). It renders
// --plugin-dir <Path>.
type SdkPluginConfig struct {
	// Type is the plugin type; the only supported value is "local".
	Type string
	// Path is the plugin directory passed to --plugin-dir.
	Path string
}

// LocalPlugin constructs an SdkPluginConfig of type "local" for the given path.
func LocalPlugin(path string) SdkPluginConfig {
	return SdkPluginConfig{Type: "local", Path: path}
}
