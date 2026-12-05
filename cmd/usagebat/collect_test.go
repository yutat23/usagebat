package main

import (
	"sync"
	"testing"
	"time"

	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/provider"
)

// gatedProvider answers only once its gate opens, and reports when it has
// started waiting.
type gatedProvider struct {
	id      string
	started chan struct{}
	gate    chan struct{}
}

func newGated(id string) *gatedProvider {
	return &gatedProvider{id: id, started: make(chan struct{}), gate: make(chan struct{})}
}

func (g *gatedProvider) ID() string { return g.id }

func (g *gatedProvider) Collect(now time.Time) model.SourceStatus {
	close(g.started)
	<-g.gate
	return model.SourceStatus{ID: g.id, Name: g.id, UpdatedAt: now}
}

// A refresh takes as long as its slowest provider, not the sum of all of
// them: every provider is asked before any has answered.
func TestCollectSourcesAsksEveryProviderAtOnce(t *testing.T) {
	a, b := newGated("a"), newGated("b")
	done := make(chan []model.SourceStatus)
	go func() { done <- collectSources([]provider.Provider{a, b}, time.Now(), nil, nil) }()

	for _, g := range []*gatedProvider{a, b} {
		select {
		case <-g.started:
		case <-time.After(5 * time.Second):
			t.Fatalf("provider %s was not asked while the other was still busy", g.id)
		}
	}
	// The slow one finishing first must not reorder the menu.
	close(b.gate)
	close(a.gate)

	got := <-done
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("statuses = %+v, want a then b in provider order", got)
	}
}

// While one provider is stuck in a subprocess, the others' figures are drawn,
// and the stuck one keeps showing what it reported last time.
func TestCollectSourcesShowsFinishedProvidersWhileOthersWait(t *testing.T) {
	fast, slow, fresh := newGated("fast"), newGated("slow"), newGated("fresh")
	close(fast.gate)
	previous := map[string]model.SourceStatus{
		"slow": {ID: "slow", Note: "last time"},
	}

	var mu sync.Mutex
	var partials [][]model.SourceStatus
	shown := make(chan struct{}, 1)
	done := make(chan []model.SourceStatus)
	go func() {
		done <- collectSources([]provider.Provider{fast, slow, fresh}, time.Now(), previous,
			func(s []model.SourceStatus) {
				mu.Lock()
				partials = append(partials, s)
				mu.Unlock()
				select {
				case shown <- struct{}{}:
				default:
				}
			})
	}()

	select {
	case <-shown:
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was shown while a provider was still busy")
	}
	mu.Lock()
	first := partials[0]
	mu.Unlock()
	// fresh has no previous status; it keeps its place as a stand-in that
	// says it is still being read, so the menu does not reshuffle later.
	if len(first) != 3 || first[0].ID != "fast" || first[1].Note != "last time" ||
		first[2].ID != "fresh" || !first[2].Pending {
		t.Fatalf("partial = %+v, want fast's new status, slow's previous one and a pending fresh", first)
	}

	close(slow.gate)
	close(fresh.gate)
	if got := <-done; len(got) != 3 || got[1].Note == "last time" {
		t.Fatalf("final = %+v, want every provider's new status", got)
	}
}

// Providers that all answer quickly are drawn once, not once per provider.
func TestCollectSourcesSkipsPartialsWhenEveryoneIsQuick(t *testing.T) {
	a, b := newGated("a"), newGated("b")
	close(a.gate)
	close(b.gate)
	calls := 0
	collectSources([]provider.Provider{a, b}, time.Now(), nil, func([]model.SourceStatus) { calls++ })
	if calls != 0 {
		t.Fatalf("partial called %d times for a collection with nothing outstanding", calls)
	}
}
