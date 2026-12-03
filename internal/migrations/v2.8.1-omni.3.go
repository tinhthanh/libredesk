package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_8_1_omni_3 adds users.omni_nickname: the name the clinic gives a customer (omi, like a Zalo
// nickname). The gateway rewrites first_name / last_name from the platform profile, so the nickname
// needs its own column. Idempotent.
func V2_8_1_omni_3(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS omni_nickname TEXT NULL`)
	return err
}
