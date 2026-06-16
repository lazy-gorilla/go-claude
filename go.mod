module github.com/lazy-gorilla/go-claude

// 1.25.8+ required: go1.25.8 fixes GO-2026-4602 (os: FileInfo can escape
// from a Root), reachable via session.ListSessions -> os.ReadDir. Consumers
// on older 1.25.x toolchains auto-download per GOTOOLCHAIN=auto.
go 1.25.8

require golang.org/x/text v0.38.0

require github.com/samber/lo v1.53.0
