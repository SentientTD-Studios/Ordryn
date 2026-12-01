package storage

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// stubLocalAgentAccess swaps the loader and clock for the test and starts from an
// empty cache. It returns a pointer to the load count.
func stubLocalAgentAccess(t *testing.T, load func(userID int) (*LocalAgentAccess, error)) (*int, *time.Time) {
	t.Helper()
	prevLoad, prevNow := localAgentAccessLoad, localAgentAccessNow
	calls := 0
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	localAgentAccessLoad = func(userID int) (*LocalAgentAccess, error) {
		calls++
		return load(userID)
	}
	localAgentAccessNow = func() time.Time { return now }
	InvalidateLocalAgentAccess()
	t.Cleanup(func() {
		localAgentAccessLoad, localAgentAccessNow = prevLoad, prevNow
		InvalidateLocalAgentAccess()
	})
	return &calls, &now
}

func accessWith(allowed map[int]bool) *LocalAgentAccess {
	a := &LocalAgentAccess{allowed: allowed}
	for id, ok := range allowed {
		if !ok {
			a.blocked = append(a.blocked, id)
		}
	}
	slices.Sort(a.blocked)
	return a
}

func TestCachedLocalAgentAccessReusesWithinTTL(t *testing.T) {
	calls, now := stubLocalAgentAccess(t, func(int) (*LocalAgentAccess, error) {
		return accessWith(map[int]bool{10: true, 20: false}), nil
	})

	for i := 0; i < 3; i++ {
		a, err := CachedLocalAgentAccess(7)
		if err != nil {
			t.Fatal(err)
		}
		if !a.Allowed(10) || a.Allowed(20) || a.Allowed(30) || !slices.Equal(a.Blocked(), []int{20}) {
			t.Fatalf("access = %+v", a)
		}
	}
	if *calls != 1 {
		t.Fatalf("loads = %d, want 1 within the TTL", *calls)
	}

	// Each user has their own entry.
	if _, err := CachedLocalAgentAccess(8); err != nil {
		t.Fatal(err)
	}
	if *calls != 2 {
		t.Fatalf("loads = %d, want 2 after a second user", *calls)
	}

	// Past the TTL the answer is read again.
	*now = now.Add(localAgentAccessTTL)
	if _, err := CachedLocalAgentAccess(7); err != nil {
		t.Fatal(err)
	}
	if *calls != 3 {
		t.Fatalf("loads = %d, want a reload after the TTL", *calls)
	}
}

func TestInvalidateLocalAgentAccessForcesReload(t *testing.T) {
	blocked := false
	calls, _ := stubLocalAgentAccess(t, func(int) (*LocalAgentAccess, error) {
		return accessWith(map[int]bool{10: !blocked}), nil
	})

	if a, _ := CachedLocalAgentAccess(7); !a.Allowed(10) {
		t.Fatal("want allowed before the change")
	}
	blocked = true
	InvalidateLocalAgentAccess()
	if a, _ := CachedLocalAgentAccess(7); a.Allowed(10) {
		t.Fatal("still allowed after invalidation")
	}
	if *calls != 2 {
		t.Fatalf("loads = %d, want 2", *calls)
	}
}

func TestCachedLocalAgentAccessDropsLoadRacingInvalidation(t *testing.T) {
	var calls *int
	calls, _ = stubLocalAgentAccess(t, func(int) (*LocalAgentAccess, error) {
		if *calls == 1 {
			// The project turns local agents off while this load is running.
			InvalidateLocalAgentAccess()
		}
		return accessWith(map[int]bool{10: *calls > 1}), nil
	})

	if _, err := CachedLocalAgentAccess(7); err != nil {
		t.Fatal(err)
	}
	// The racing load answered that one call but was not kept.
	if a, _ := CachedLocalAgentAccess(7); !a.Allowed(10) || *calls != 2 {
		t.Fatalf("calls=%d allowed=%v, want a fresh load", *calls, a.Allowed(10))
	}
}

func TestCachedLocalAgentAccessDoesNotCacheErrors(t *testing.T) {
	fail := true
	calls, _ := stubLocalAgentAccess(t, func(int) (*LocalAgentAccess, error) {
		if fail {
			return nil, errors.New("db down")
		}
		return accessWith(map[int]bool{10: true}), nil
	})

	if _, err := CachedLocalAgentAccess(7); err == nil {
		t.Fatal("want the load error")
	}
	fail = false
	if a, err := CachedLocalAgentAccess(7); err != nil || !a.Allowed(10) {
		t.Fatalf("after recovery: %v %v", a, err)
	}
	if *calls != 2 {
		t.Fatalf("loads = %d, want 2", *calls)
	}
}

func TestCachedLocalAgentAccessStaysBounded(t *testing.T) {
	_, now := stubLocalAgentAccess(t, func(int) (*LocalAgentAccess, error) {
		return accessWith(nil), nil
	})
	for id := 1; id <= localAgentAccessMaxUsers; id++ {
		if _, err := CachedLocalAgentAccess(id); err != nil {
			t.Fatal(err)
		}
	}
	// Full of fresh entries: the next one starts the cache over.
	if _, err := CachedLocalAgentAccess(localAgentAccessMaxUsers + 1); err != nil {
		t.Fatal(err)
	}
	if n := len(localAgentAccessCache.entries); n != 1 {
		t.Fatalf("entries = %d, want 1 after starting over", n)
	}

	// Expired entries are dropped first, keeping fresh ones.
	*now = now.Add(localAgentAccessTTL)
	for id := 2; id <= localAgentAccessMaxUsers; id++ {
		if _, err := CachedLocalAgentAccess(id); err != nil {
			t.Fatal(err)
		}
	}
	*now = now.Add(time.Second)
	if _, err := CachedLocalAgentAccess(localAgentAccessMaxUsers + 2); err != nil {
		t.Fatal(err)
	}
	if n := len(localAgentAccessCache.entries); n != localAgentAccessMaxUsers {
		t.Fatalf("entries = %d, want the expired one dropped and the rest kept", n)
	}
}

func TestLocalAgentAccessBlockedIsACopy(t *testing.T) {
	a := accessWith(map[int]bool{20: false})
	got := a.Blocked()
	got[0] = 99
	if a.Blocked()[0] != 20 {
		t.Fatal("Blocked exposed the cached slice")
	}
	var none *LocalAgentAccess
	if none.Allowed(1) || none.Blocked() != nil {
		t.Fatal("nil access should allow nothing")
	}
}
