package src

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

// randomHex is n random bytes as lower case hex.
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand.Read never fails, it crashes the program instead.
	return hex.EncodeToString(b)
}

// rfc3339 formats t as RFC 3339 in UTC with millisecond precision, eg: `2025-01-02T03:04:05.678Z`.
func rfc3339(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z07:00")
}

// normalizeHost lower cases host & drops IPv6 brackets & a trailing dot.
func normalizeHost(host string) string {
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	return strings.ToLower(strings.TrimSuffix(host, "."))
}

func ptr[T any](value T) *T {
	return &value
}
