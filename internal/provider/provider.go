// Package provider defines the contract every usage source implements.
package provider

import (
	"time"

	"github.com/yutat23/usagebat/internal/model"
)

// Provider collects the current usage state for one tool.
//
// Collect is never called concurrently with itself or RequestAuthoritative
// on the same provider, so implementations may keep unsynchronised caches
// between calls. Different providers are collected in parallel, and a call may
// run on a different goroutine each time. A provider must not share mutable
// state with another one, and should still not block for long: the refresh
// waits for its slowest provider.
type Provider interface {
	// ID is a stable provider or profile identifier.
	ID() string
	// Collect returns the state as of now.
	Collect(now time.Time) model.SourceStatus
}

// Authoritative is implemented by providers that normally read something
// cheap and cached, but can go and ask the service directly when asked.
//
// A scheduled refresh stays cheap; a refresh the user asked for is worth a
// subprocess and a few seconds, because the reason to press it is doubting the
// number on screen.
type Authoritative interface {
	// RequestAuthoritative makes the next Collect fetch a live reading. It is
	// called from the same goroutine as Collect.
	RequestAuthoritative()
}
