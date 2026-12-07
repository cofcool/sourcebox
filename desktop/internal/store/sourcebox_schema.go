package store

import (
	"encoding/json"
	"strings"
)

const sourceboxSchema = `
CREATE TABLE IF NOT EXISTS sourcebox_notes (
  id TEXT PRIMARY KEY NOT NULL,
  content TEXT NOT NULL DEFAULT '',
  date TEXT,
  state TEXT NOT NULL DEFAULT 'NORMAL'
);
CREATE TABLE IF NOT EXISTS sourcebox_todos (
  id TEXT PRIMARY KEY NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL DEFAULT 'todo',
  remark TEXT,
  type TEXT NOT NULL DEFAULT 'todo',
  category TEXT,
  refs TEXT,
  start TEXT,
  end TEXT
);
CREATE TABLE IF NOT EXISTS sourcebox_commands (
  id TEXT PRIMARY KEY,
  cmd TEXT NOT NULL,
  alias TEXT,
  tags TEXT NOT NULL DEFAULT '',
  remark TEXT,
  frequency INTEGER,
  create_time TEXT,
  update_time TEXT
);
CREATE TABLE IF NOT EXISTS sourcebox_actions (
  id TEXT PRIMARY KEY NOT NULL,
  name TEXT NOT NULL,
  icon TEXT,
  action_index TEXT,
  device TEXT,
  type TEXT NOT NULL DEFAULT 'record',
  state TEXT NOT NULL DEFAULT 'todo',
  category TEXT,
  rating INTEGER,
  comments_json TEXT NOT NULL DEFAULT '[]',
  labels TEXT,
  refs TEXT,
  remark TEXT,
  start_at TEXT,
  end_at TEXT,
  duration INTEGER,
  create_time TEXT,
  update_time TEXT,
  other_json TEXT
);
CREATE TABLE IF NOT EXISTS sourcebox_action_comments (
  id TEXT PRIMARY KEY NOT NULL,
  action_id TEXT NOT NULL,
  content TEXT NOT NULL DEFAULT '',
  create_time TEXT
);
CREATE TABLE IF NOT EXISTS sourcebox_checklists (
  id TEXT PRIMARY KEY NOT NULL,
  action_id TEXT NOT NULL,
  content TEXT NOT NULL DEFAULT '',
  first_value INTEGER NOT NULL DEFAULT 0,
  last_value INTEGER NOT NULL DEFAULT 0,
  current_value INTEGER NOT NULL DEFAULT 0,
  create_time TEXT,
  update_time TEXT
);
CREATE TABLE IF NOT EXISTS sourcebox_habits (
  id TEXT,
  category TEXT NOT NULL DEFAULT 'check',
  action_id TEXT,
  note TEXT,
  unit TEXT,
  freq_num INTEGER,
  freq_den INTEGER,
  question TEXT,
  target_value INTEGER,
  target_type TEXT,
  create_time TEXT,
  update_time TEXT,
  PRIMARY KEY(id, action_id)
);
CREATE TABLE IF NOT EXISTS sourcebox_action_types (
  id TEXT PRIMARY KEY NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  type TEXT NOT NULL DEFAULT '',
  create_time TEXT
);
CREATE TABLE IF NOT EXISTS sourcebox_recommendations (
  id TEXT PRIMARY KEY NOT NULL,
  data_id TEXT NOT NULL,
  table_name TEXT NOT NULL,
  create_time TEXT,
  update_time TEXT,
  deleted INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS sourcebox_tool_definitions (
  id TEXT PRIMARY KEY NOT NULL,
  description TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS sourcebox_tool_arguments (
  tool_id TEXT NOT NULL,
  key TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  default_value TEXT NOT NULL DEFAULT '',
  required INTEGER NOT NULL DEFAULT 0,
  demo TEXT NOT NULL DEFAULT '',
  PRIMARY KEY(tool_id, key)
);
CREATE TABLE IF NOT EXISTS sourcebox_tool_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source_json TEXT,
  tool TEXT NOT NULL DEFAULT '',
  action TEXT NOT NULL DEFAULT '',
  success INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS sourcebox_habit_value_changes (
  checklist_id TEXT PRIMARY KEY NOT NULL,
  checklist_id_ref TEXT NOT NULL,
  content TEXT NOT NULL DEFAULT '',
  first_value INTEGER NOT NULL DEFAULT 0,
  last_value INTEGER NOT NULL DEFAULT 0,
  current_value INTEGER NOT NULL DEFAULT 0,
  create_time TEXT,
  update_time TEXT
);
CREATE TABLE IF NOT EXISTS sourcebox_metadata (
  key TEXT PRIMARY KEY NOT NULL,
  value TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS sourcebox_sync_state (
  dataset TEXT PRIMARY KEY NOT NULL,
  synced_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sourcebox_pending_changes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  entity TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  operation TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sourcebox_pending_actions (
  pending_id INTEGER PRIMARY KEY NOT NULL,
  id TEXT NOT NULL,
  name TEXT NOT NULL,
  icon TEXT,
  action_index TEXT,
  device TEXT,
  type TEXT NOT NULL,
  state TEXT NOT NULL,
  category TEXT,
  rating INTEGER,
  comments_json TEXT NOT NULL DEFAULT '[]',
  labels TEXT,
  refs TEXT,
  remark TEXT,
  start_at TEXT,
  end_at TEXT,
  duration INTEGER,
  create_time TEXT,
  update_time TEXT
);
CREATE TABLE IF NOT EXISTS sourcebox_pending_habits (
  pending_id INTEGER PRIMARY KEY NOT NULL,
  id TEXT,
  action_id TEXT NOT NULL,
  category TEXT NOT NULL,
  note TEXT,
  unit TEXT,
  freq_num INTEGER,
  freq_den INTEGER,
  question TEXT,
  target_value INTEGER,
  target_type TEXT,
  create_time TEXT,
  update_time TEXT
);
CREATE TABLE IF NOT EXISTS sourcebox_pending_action_comments (
  pending_id INTEGER PRIMARY KEY NOT NULL,
  id TEXT NOT NULL,
  action_id TEXT NOT NULL,
  content TEXT NOT NULL,
  create_time TEXT,
  update_time TEXT
);
CREATE TABLE IF NOT EXISTS sourcebox_pending_checklists (
  pending_id INTEGER PRIMARY KEY NOT NULL,
  id TEXT NOT NULL,
  action_id TEXT NOT NULL,
  content TEXT NOT NULL,
  first_value INTEGER NOT NULL,
  last_value INTEGER NOT NULL,
  current_value INTEGER NOT NULL,
  create_time TEXT,
  update_time TEXT
);
CREATE INDEX IF NOT EXISTS idx_sourcebox_actions_type_state_start
  ON sourcebox_actions(type, state, start_at);
CREATE INDEX IF NOT EXISTS idx_sourcebox_todos_state_start
  ON sourcebox_todos(state, start);
CREATE INDEX IF NOT EXISTS idx_sourcebox_comments_action
  ON sourcebox_action_comments(action_id, create_time);
CREATE INDEX IF NOT EXISTS idx_sourcebox_checklists_action
  ON sourcebox_checklists(action_id, first_value);
CREATE INDEX IF NOT EXISTS idx_sourcebox_habits_action
  ON sourcebox_habits(action_id);
CREATE INDEX IF NOT EXISTS idx_sourcebox_recommendations_data
  ON sourcebox_recommendations(table_name, data_id);
CREATE INDEX IF NOT EXISTS idx_sourcebox_pending_order
  ON sourcebox_pending_changes(id);
`

func (s *Store) migrateSourcebox() error {
	_, err := s.db.Exec(sourceboxSchema)
	if err != nil {
		return err
	}
	if err := s.migrateSourceboxCommandTags(); err != nil {
		return err
	}
	for _, table := range []string{
		"sourcebox_photo_albums",
		"sourcebox_photos",
		"sourcebox_smart_albums",
		"sourcebox_photo_backup_jobs",
		"sourcebox_photo_backup_config",
	} {
		if _, err := s.db.Exec("DROP TABLE IF EXISTS " + table); err != nil {
			return err
		}
	}
	rows, err := s.db.Query(`PRAGMA table_info(sourcebox_recommendations)`)
	if err != nil {
		return err
	}
	hasDeleted := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, kind string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		if name == "deleted" {
			hasDeleted = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !hasDeleted {
		_, err = s.db.Exec(`ALTER TABLE sourcebox_recommendations
ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0`)
		if err != nil {
			return err
		}
	}
	return s.migrateSourceboxCommandRecommendations()
}

func (s *Store) migrateSourceboxCommandRecommendations() error {
	var exists int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master
WHERE type='table' AND name='sourcebox_command_recommendations'`).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT OR IGNORE INTO sourcebox_recommendations
(id,data_id,table_name,create_time,update_time,deleted)
SELECT 'local-command-recommendation:'||command_id,command_id,'command_record',
CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,0 FROM sourcebox_command_recommendations`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DROP TABLE sourcebox_command_recommendations`); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) migrateSourceboxCommandTags() error {
	rows, err := s.db.Query(`PRAGMA table_info(sourcebox_commands)`)
	if err != nil {
		return err
	}
	hasTags, hasLegacyTags := false, false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, kind string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		switch name {
		case "tags":
			hasTags = true
		case "tags_json":
			hasLegacyTags = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	migratedLegacyTags := !hasTags && hasLegacyTags
	if migratedLegacyTags {
		if _, err := s.db.Exec(`ALTER TABLE sourcebox_commands RENAME COLUMN tags_json TO tags`); err != nil {
			return err
		}
	}
	if !migratedLegacyTags {
		return nil
	}

	rows, err = s.db.Query(`SELECT id,tags FROM sourcebox_commands`)
	if err != nil {
		return err
	}
	type commandTags struct {
		id   string
		tags string
	}
	var commands []commandTags
	for rows.Next() {
		var command commandTags
		if err := rows.Scan(&command.id, &command.tags); err != nil {
			rows.Close()
			return err
		}
		commands = append(commands, command)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, command := range commands {
		var tags []string
		if err := json.Unmarshal([]byte(command.tags), &tags); err != nil {
			tags = splitCommandTags(command.tags)
		}
		if _, err := s.db.Exec(`UPDATE sourcebox_commands SET tags=? WHERE id=?`,
			strings.Join(tags, ","), command.id); err != nil {
			return err
		}
	}
	return nil
}
