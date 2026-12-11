package domain

import (
	"context"

	"GoTodo/internal/actorctx"
	"GoTodo/internal/live"
	"GoTodo/internal/storage"
)

// actorVia is how the request's user is acting: "" directly, or
// actorctx.ViaLocalAgent when their local AI agent is acting as them.
func actorVia(ctx context.Context) string {
	kind, _ := actorctx.Via(ctx)
	return kind
}

// viaEventMeta marks task history metadata with how the change was made, so
// history can say "via AI agent".
func viaEventMeta(ctx context.Context, meta map[string]interface{}) map[string]interface{} {
	via := actorVia(ctx)
	if via == "" {
		return meta
	}
	out := make(map[string]interface{}, len(meta)+1)
	for k, v := range meta {
		out[k] = v
	}
	out["via"] = via
	return out
}

// logTaskEvent records task history, marked when a local AI agent made the change.
func logTaskEvent(ctx context.Context, taskID, userID int, eventType string, meta map[string]interface{}) {
	_ = storage.LogTaskEvent(taskID, userID, eventType, viaEventMeta(ctx, meta))
}

// viaHookMeta marks an outbound event when a local AI agent made the change.
// It returns meta unchanged otherwise, so a nil meta stays nil.
func viaHookMeta(ctx context.Context, meta *live.TaskHookMeta) *live.TaskHookMeta {
	via := actorVia(ctx)
	if via == "" {
		return meta
	}
	if meta == nil {
		meta = &live.TaskHookMeta{}
	}
	meta.ActorVia = via
	return meta
}
