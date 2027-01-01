package common

import "strings"

// TracksTextUsage excludes realtime sockets, asynchronous tasks and media uploads.
func (i *RelayInfo) TracksTextUsage() bool {
	if i == nil {
		return false
	}
	path, _, _ := strings.Cut(i.RequestURLPath, "?")
	switch strings.TrimSuffix(path, "/") {
	case "/v1/messages", "/v1/chat/completions", "/v1/completions", "/v1/responses":
		return true
	}
	return strings.HasSuffix(path, ":streamGenerateContent") || strings.HasSuffix(path, ":generateContent")
}
