package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_8_1_omni_2 creates conversation_pins: conversations an agent pinned to the top of their list
// (omi, like pinning a chat in Zalo or Messenger). Per agent, synced across their devices. Idempotent:
// a fresh install runs every migration after schema.sql.
func V2_8_1_omni_2(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS conversation_pins (
			user_id BIGINT REFERENCES users(id) ON DELETE CASCADE ON UPDATE CASCADE NOT NULL,
			conversation_id BIGINT REFERENCES conversations(id) ON DELETE CASCADE ON UPDATE CASCADE NOT NULL,
			created_at TIMESTAMPTZ DEFAULT NOW() NOT NULL,
			PRIMARY KEY (user_id, conversation_id)
		)`)
	return err
}
