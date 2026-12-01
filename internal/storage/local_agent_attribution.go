package storage

import (
	"context"
	"fmt"
)

// MigrateLocalAgentAttribution records when a user's local AI agent acted as
// them: on comments (how they were posted, and with which key) and on
// notifications (so "via AI agent" reaches the inbox and emails). Task history
// keeps it in task_events.metadata instead.
func MigrateLocalAgentAttribution() error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)

	for _, q := range []string{
		`ALTER TABLE task_comments ADD COLUMN IF NOT EXISTS via TEXT`,
		`ALTER TABLE task_comments ADD COLUMN IF NOT EXISTS via_key_id INTEGER REFERENCES api_keys(id) ON DELETE SET NULL`,
		`ALTER TABLE user_notifications ADD COLUMN IF NOT EXISTS actor_via TEXT`,
	} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			return fmt.Errorf("local agent attribution: %w", err)
		}
	}
	return nil
}
