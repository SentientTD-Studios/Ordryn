package actorctx

import (
	"context"
	"testing"
)

func TestVia(t *testing.T) {
	if kind, id := Via(context.Background()); kind != "" || id != 0 {
		t.Fatalf("plain context: %q %d", kind, id)
	}
	//nolint:staticcheck // a nil context must not panic
	if kind, _ := Via(nil); kind != "" {
		t.Fatalf("nil context: %q", kind)
	}
	ctx := WithLocalAgent(context.Background(), 42)
	if kind, id := Via(ctx); kind != ViaLocalAgent || id != 42 {
		t.Fatalf("local agent: %q %d", kind, id)
	}
	// Derived contexts keep it.
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	if kind, _ := Via(child); kind != ViaLocalAgent {
		t.Fatalf("child context: %q", kind)
	}
}
