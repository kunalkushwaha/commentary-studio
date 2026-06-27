package registry

import (
	"context"
	"errors"
	"testing"
)

func TestRegistry_CachesHitsAndMisses(t *testing.T) {
	calls := 0
	reg := NewWithLoader(func(_ context.Context, id string) (StreamConfig, bool, error) {
		calls++
		if id == "known" {
			return StreamConfig{Domain: "cricket", PersonaID: "excited-hi-anchor", Language: "hi"}, true, nil
		}
		return StreamConfig{}, false, nil
	})
	ctx := context.Background()

	c, ok := reg.Get(ctx, "known")
	if !ok || c.PersonaID != "excited-hi-anchor" || c.Language != "hi" {
		t.Fatalf("hit wrong: %+v ok=%v", c, ok)
	}
	reg.Get(ctx, "known") // cached
	if calls != 1 {
		t.Errorf("hit not cached: loader called %d times", calls)
	}

	if _, ok := reg.Get(ctx, "missing"); ok {
		t.Error("missing stream should not be found")
	}
	reg.Get(ctx, "missing") // cached miss
	if calls != 2 {
		t.Errorf("miss not cached: loader called %d times total", calls)
	}
}

func TestRegistry_LoaderErrorFallsBack(t *testing.T) {
	reg := NewWithLoader(func(_ context.Context, _ string) (StreamConfig, bool, error) {
		return StreamConfig{}, false, errors.New("db down")
	})
	if _, ok := reg.Get(context.Background(), "x"); ok {
		t.Error("loader error should yield not-found (fall back to defaults)")
	}
}

func TestRegistry_Invalidate(t *testing.T) {
	calls := 0
	reg := NewWithLoader(func(_ context.Context, _ string) (StreamConfig, bool, error) {
		calls++
		return StreamConfig{Domain: "cricket"}, true, nil
	})
	ctx := context.Background()
	reg.Get(ctx, "s")
	reg.Invalidate("s")
	reg.Get(ctx, "s")
	if calls != 2 {
		t.Errorf("invalidate should force reload: calls=%d", calls)
	}
}
