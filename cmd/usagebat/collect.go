package main

import (
	"time"

	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/provider"
)

// partialInterval is how often a collection still waiting on a slow provider
// shows what the others have already returned. A refresh that only reads
// caches finishes well inside it and draws once, so the menu does not flicker
// through intermediate states on every scheduled tick.
const partialInterval = 300 * time.Millisecond

// collectSources asks every provider at once and returns their statuses in
// provider order.
//
// The providers are independent of one another — separate accounts, separate
// CLIs — so the slowest one, not the sum of all of them, sets how long a
// refresh takes. Each provider still runs on exactly one goroutine per
// collection, and the call does not return until all of them have finished, so
// the unsynchronised state a provider keeps between calls is never touched by
// two goroutines at once, and a second refresh cannot start a duplicate
// subprocess while the first is still waiting on one.
//
// While any provider is outstanding, partial is called at most once per
// partialInterval with the statuses so far. A provider that has not answered
// yet is represented by previous, its status from the last collection, or by
// a Pending stand-in when it has none. partial may be nil.
func collectSources(providers []provider.Provider, now time.Time,
	previous map[string]model.SourceStatus, partial func([]model.SourceStatus)) []model.SourceStatus {
	type result struct {
		index  int
		status model.SourceStatus
	}
	results := make(chan result, len(providers))
	for i, p := range providers {
		go func(i int, p provider.Provider) {
			results <- result{i, p.Collect(now)}
		}(i, p)
	}

	statuses := make([]model.SourceStatus, len(providers))
	done := make([]bool, len(providers))
	var tick <-chan time.Time
	if partial != nil {
		ticker := time.NewTicker(partialInterval)
		defer ticker.Stop()
		tick = ticker.C
	}
	dirty := false
	for pending := len(providers); pending > 0; {
		select {
		case r := <-results:
			statuses[r.index], done[r.index] = r.status, true
			pending--
			dirty = true
		case <-tick:
			if !dirty {
				continue
			}
			dirty = false
			shown := make([]model.SourceStatus, 0, len(providers))
			for i, p := range providers {
				if done[i] {
					shown = append(shown, statuses[i])
				} else if prev, ok := previous[p.ID()]; ok {
					shown = append(shown, prev)
				} else {
					shown = append(shown, model.SourceStatus{
						ID: p.ID(), Name: serviceName(sourceFamily(p.ID())), Pending: true,
					})
				}
			}
			partial(shown)
		}
	}
	return statuses
}

// sourcesByID indexes a snapshot's statuses for collectSources' previous.
func sourcesByID(snap *model.Snapshot) map[string]model.SourceStatus {
	if snap == nil {
		return nil
	}
	out := make(map[string]model.SourceStatus, len(snap.Sources))
	for _, s := range snap.Sources {
		out[s.ID] = s
	}
	return out
}
