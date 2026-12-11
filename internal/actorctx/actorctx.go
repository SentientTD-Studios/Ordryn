// Package actorctx records on a request's context how the signed-in user is
// acting, so writes can say "via AI agent" when a local agent key made them.
// It sits below both the auth middleware and the domain package.
package actorctx

import "context"

// ViaLocalAgent marks a change made by the user's local AI agent (a local
// agent key acting as them).
const ViaLocalAgent = "local_agent"

type viaKey struct{}

type via struct {
	kind  string
	keyID int
}

// WithLocalAgent marks ctx as a request from local agent key keyID.
func WithLocalAgent(ctx context.Context, keyID int) context.Context {
	return context.WithValue(ctx, viaKey{}, via{kind: ViaLocalAgent, keyID: keyID})
}

// Via returns how the request's user is acting ("" when directly) and the key
// behind it (0 when none).
func Via(ctx context.Context) (kind string, keyID int) {
	if ctx == nil {
		return "", 0
	}
	v, _ := ctx.Value(viaKey{}).(via)
	return v.kind, v.keyID
}
