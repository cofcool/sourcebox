package store

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStoreCommandRoundTrip(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := Command{ID: "test.custom", Name: "Echo", Kind: "custom", Executable: "echo", Args: []string{"hello"}, TimeoutSeconds: 5}
	if err := s.SaveCommand(c); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetCommand(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Args) != 1 || got.Args[0] != "hello" {
		t.Fatalf("unexpected args: %#v", got.Args)
	}
}

func TestClearDatabasePreservesApplicationSettingsAndBuiltins(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.SetConfig("api.base_url", "https://api.example.com"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCommand(Command{
		ID: "custom.test", Name: "Custom", Kind: "custom", Executable: "echo", TimeoutSeconds: 5,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddHistory(History{CommandID: "custom.test", Command: "Custom"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveClipboardContent("local clipboard"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSourceboxSnapshot(SourceboxSnapshot{
		Actions: []SourceboxExport{{
			Record: SourceboxAction{ID: "action-1", Name: "Book", Type: "book", State: "todo"},
		}},
		Notes: []SourceboxNote{{ID: "note-1", Content: "note"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.EnqueueSourceboxActionSave(SourceboxAction{
		ID: "pending-1", Name: "Pending", Type: "book", State: "todo",
	}); err != nil {
		t.Fatal(err)
	}

	if err := s.ClearDatabase(); err != nil {
		t.Fatal(err)
	}
	config, err := s.GetConfig("api.base_url")
	if err != nil || config != "https://api.example.com" {
		t.Fatalf("preserved app config = %q, error = %v", config, err)
	}
	commands, err := s.ListCommands()
	if err != nil {
		t.Fatal(err)
	}
	if len(commands) != 3 {
		t.Fatalf("commands after clear = %+v", commands)
	}
	for _, command := range commands {
		if command.Kind != "builtin" {
			t.Fatalf("custom command was not cleared: %+v", command)
		}
	}
	history, err := s.ListHistory(50)
	if err != nil || len(history) != 0 {
		t.Fatalf("history after clear = %+v, error = %v", history, err)
	}
	counts, err := s.SourceboxCounts()
	if err != nil {
		t.Fatal(err)
	}
	if counts.Actions != 0 || counts.Notes != 0 {
		t.Fatalf("Sourcebox counts after clear = %+v", counts)
	}
	clipboardEntries, err := s.ListClipboardEntries()
	if err != nil || len(clipboardEntries) != 0 {
		t.Fatalf("clipboard entries after database clear = %+v, error = %v", clipboardEntries, err)
	}
	pending, err := s.SourceboxPendingChanges()
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending changes after clear = %+v, error = %v", pending, err)
	}
}

func TestSourceboxSnapshotMapsAndroidFieldsToSQLite(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	date, category, target := "2026-11-24", "health", 7
	device, created := "reader", "2026-11-20 09:00:00"
	snapshot := SourceboxSnapshot{
		Actions: []SourceboxExport{{
			Record: SourceboxAction{
				ID: "action-1", Name: "Walk", Type: "habit", State: "doing",
				Category: &category, Comments: []string{"daily"}, Rating: &target,
				Start: &date, Duration: &target, Device: &device, CreateTime: &created,
			},
			Comments: []SourceboxActionComment{{ID: "comment-1", ActionID: "action-1", Content: "good"}},
			Checklists: []SourceboxChecklist{{ID: "check-1", ActionID: "action-1", Content: "steps",
				First: 1, Last: 7, Current: 3}},
			Habit: &SourceboxHabit{ID: &date, ActionID: stringPointer("action-1"),
				Category: "check", FreqNum: &target, FreqDen: &target, TargetValue: &target},
		}},
		Notes:           []SourceboxNote{{ID: "note-1", Content: "memo", Date: &date, State: "NORMAL"}},
		ActionTypes:     []SourceboxActionType{{ID: "type-1", Name: "Habit", Type: "habit"}},
		Recommendations: []SourceboxRecommendation{{ID: "recommend-1", DataID: "action-1", Table: "action"}},
	}
	if err := s.SaveSourceboxSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	counts, err := s.SourceboxCounts()
	if err != nil {
		t.Fatal(err)
	}
	if counts.Actions != 1 || counts.Habits != 1 || counts.Comments != 1 ||
		counts.Checklists != 1 || counts.Notes != 1 || counts.ActionTypes != 1 ||
		counts.Recommendations != 1 {
		t.Fatalf("unexpected persisted counts: %+v", counts)
	}

	var name, actionType, comments string
	var duration int
	if err := s.db.QueryRow(`SELECT name,type,comments_json,duration FROM sourcebox_actions WHERE id=?`,
		"action-1").Scan(&name, &actionType, &comments, &duration); err != nil {
		t.Fatal(err)
	}
	if name != "Walk" || actionType != "habit" || comments != `["daily"]` || duration != 7 {
		t.Fatalf("action fields were not mapped: %q %q %q %d", name, actionType, comments, duration)
	}
	actions, err := s.ListSourceboxActions("", 0)
	if err != nil || len(actions) != 1 || actions[0].Device != device || actions[0].CreateTime != created {
		t.Fatalf("action summary details = %+v, error = %v", actions, err)
	}
}

func TestSourceboxHabitPendingChangesAreQueryableAndCompletable(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	now := "2026-03-01 09:00:00"
	frequencyNum, frequencyDen := 1, 7
	record := SourceboxHabitRecord{
		Action: SourceboxAction{
			ID: "habit-1", Name: "Morning walk", Type: "habit", State: "doing",
			Start: &now, CreateTime: &now,
		},
		Habit: SourceboxHabit{
			Category: "check", FreqNum: &frequencyNum, FreqDen: &frequencyDen,
		},
	}
	if err := s.EnqueueSourceboxHabitSave(record); err != nil {
		t.Fatal(err)
	}
	habits, err := s.ListSourceboxHabits("walk", "doing")
	if err != nil {
		t.Fatal(err)
	}
	if len(habits) != 1 || habits[0].Action.ID != "habit-1" || habits[0].Habit.Category != "check" {
		t.Fatalf("active habits = %+v", habits)
	}

	if _, err := s.EnqueueSourceboxHabitValue("habit-1", 1); err != nil {
		t.Fatal(err)
	}
	changes, err := s.SourceboxPendingChanges()
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 || changes[0].Operation != "habit-save" ||
		changes[1].Operation != "habit-value" || changes[1].Checklist == nil ||
		changes[1].Checklist.Current != 1 {
		t.Fatalf("habit pending changes = %+v", changes)
	}

	archived := record
	archived.Action.State = "cancel"
	if err := s.EnqueueSourceboxHabitSave(archived); err != nil {
		t.Fatal(err)
	}
	habits, err = s.ListSourceboxHabits("", "cancel")
	if err != nil {
		t.Fatal(err)
	}
	if len(habits) != 1 || habits[0].Action.State != "cancel" {
		t.Fatalf("archived habits = %+v", habits)
	}

	for _, change := range changes {
		if err := s.CompleteSourceboxChange(change); err != nil {
			t.Fatal(err)
		}
	}
	finalChanges, err := s.SourceboxPendingChanges()
	if err != nil {
		t.Fatal(err)
	}
	if len(finalChanges) != 1 || finalChanges[0].Operation != "habit-save" {
		t.Fatalf("remaining habit changes = %+v", finalChanges)
	}
}

func TestSourceboxCommandsCanBeListedAndUpdated(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	id, alias, remark := "command-1", "@test", "example"
	frequency := 3
	command := SourceboxCommand{
		ID: &id, Cmd: "echo hello", Alias: &alias, Tags: []string{"#test"},
		Remark: &remark, Frequency: &frequency,
	}
	if err := s.SaveSourceboxCommand(command); err != nil {
		t.Fatal(err)
	}
	var storedTags string
	if err := s.db.QueryRow(`SELECT tags FROM sourcebox_commands WHERE id=?`, id).Scan(&storedTags); err != nil {
		t.Fatal(err)
	}
	if storedTags != "#test" {
		t.Fatalf("stored tags = %q; want comma-delimited tags", storedTags)
	}
	command.Cmd = "echo updated"
	if err := s.SaveSourceboxCommand(command); err != nil {
		t.Fatal(err)
	}

	commands, err := s.ListSourceboxCommands()
	if err != nil {
		t.Fatal(err)
	}
	if len(commands) != 1 || commands[0].ID == nil || *commands[0].ID != id ||
		commands[0].Cmd != "echo updated" || commands[0].Alias == nil ||
		*commands[0].Alias != alias || !reflect.DeepEqual(commands[0].Tags, []string{"#test"}) ||
		commands[0].Remark == nil || *commands[0].Remark != remark ||
		commands[0].Frequency == nil || *commands[0].Frequency != frequency {
		t.Fatalf("unexpected Sourcebox commands: %+v", commands)
	}
}

func TestSourceboxCommandsAreListedByCreationTimeDescending(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	oldID, newID := "command-old", "command-new"
	oldTime, newTime := "2026-01-01 10:00:00", "2026-02-01 10:00:00"
	for _, command := range []SourceboxCommand{
		{ID: &oldID, Cmd: "old", CreateTime: &oldTime},
		{ID: &newID, Cmd: "new", CreateTime: &newTime},
	} {
		if err := s.SaveSourceboxCommand(command); err != nil {
			t.Fatal(err)
		}
	}

	commands, err := s.ListSourceboxCommands()
	if err != nil {
		t.Fatal(err)
	}
	if len(commands) != 2 || commands[0].Cmd != "new" || commands[1].Cmd != "old" {
		t.Fatalf("commands are not ordered by creation time descending: %+v", commands)
	}
}

func TestSourceboxCommandTagsMigrationConvertsLegacyJSON(t *testing.T) {
	dataDir := t.TempDir()
	legacyDB, err := sql.Open("sqlite", filepath.Join(dataDir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacyDB.Exec(`CREATE TABLE sourcebox_commands (
id TEXT PRIMARY KEY,cmd TEXT NOT NULL,alias TEXT,tags_json TEXT NOT NULL DEFAULT '[]',
remark TEXT,frequency INTEGER,create_time TEXT,update_time TEXT
)`)
	if err != nil {
		legacyDB.Close()
		t.Fatal(err)
	}
	if _, err := legacyDB.Exec(`INSERT INTO sourcebox_commands(id,cmd,tags_json)
VALUES('command-1','echo hello','["#one","#two"]')`); err != nil {
		legacyDB.Close()
		t.Fatal(err)
	}
	if err := legacyDB.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	commands, err := s.ListSourceboxCommands()
	if err != nil {
		t.Fatal(err)
	}
	if len(commands) != 1 || !reflect.DeepEqual(commands[0].Tags, []string{"#one", "#two"}) {
		t.Fatalf("legacy command tags = %+v", commands)
	}
	var tags string
	if err := s.db.QueryRow(`SELECT tags FROM sourcebox_commands WHERE id='command-1'`).Scan(&tags); err != nil {
		t.Fatal(err)
	}
	if tags != "#one,#two" {
		t.Fatalf("migrated tags = %q; want comma-delimited tags", tags)
	}
}

func TestPendingRecordDetailsAreReadAndCompleted(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SaveSourceboxAction(SourceboxAction{
		ID: "record-1", Name: "Task", Type: "record", State: "todo",
	}); err != nil {
		t.Fatal(err)
	}

	comment := SourceboxActionComment{
		ID: "comment-1", ActionID: "record-1", Content: "Progress",
		CreateTime: stringPointer("2026-12-01 10:00:00"),
	}
	checklist := SourceboxChecklist{
		ID: "check-1", ActionID: "record-1", Content: "Review",
		First: 0, Last: 3, Current: 1,
	}
	if err := s.EnqueueSourceboxActionCommentSave(comment); err != nil {
		t.Fatal(err)
	}
	if err := s.EnqueueSourceboxChecklistSave(checklist); err != nil {
		t.Fatal(err)
	}
	changes, err := s.SourceboxPendingChanges()
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 || changes[0].Comment == nil || changes[1].Checklist == nil {
		t.Fatalf("pending record details = %+v", changes)
	}
	comments, err := s.ListSourceboxActionComments("record-1")
	if err != nil || len(comments) != 1 || comments[0].Content != "Progress" {
		t.Fatalf("comments = %+v, error = %v", comments, err)
	}
	checklists, err := s.ListSourceboxChecklists("record-1")
	if err != nil || len(checklists) != 1 || checklists[0].Content != "Review" {
		t.Fatalf("checklists = %+v, error = %v", checklists, err)
	}
	for _, change := range changes {
		if err := s.CompleteSourceboxChange(change); err != nil {
			t.Fatal(err)
		}
	}
	changes, err = s.SourceboxPendingChanges()
	if err != nil || len(changes) != 0 {
		t.Fatalf("completed changes = %+v, error = %v", changes, err)
	}

	if err := s.EnqueueSourceboxChecklistDelete("check-1"); err != nil {
		t.Fatal(err)
	}
	checklists, err = s.ListSourceboxChecklists("record-1")
	if err != nil || len(checklists) != 0 {
		t.Fatalf("locally deleted checklists = %+v, error = %v", checklists, err)
	}
	changes, err = s.SourceboxPendingChanges()
	if err != nil || len(changes) != 1 || changes[0].Entity != "action-checklist" ||
		changes[0].Operation != "delete" {
		t.Fatalf("pending checklist delete = %+v, error = %v", changes, err)
	}
	if err := s.CompleteSourceboxChange(changes[0]); err != nil {
		t.Fatal(err)
	}
}

func TestSourceboxSchemaIncludesAndroidModelFields(t *testing.T) {
	dataDir := t.TempDir()
	legacyDB, err := sql.Open("sqlite", filepath.Join(dataDir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{
		"sourcebox_photo_albums",
		"sourcebox_photos",
		"sourcebox_smart_albums",
		"sourcebox_photo_backup_jobs",
		"sourcebox_photo_backup_config",
	} {
		if _, err := legacyDB.Exec("CREATE TABLE " + table + " (id TEXT)"); err != nil {
			legacyDB.Close()
			t.Fatal(err)
		}
	}
	if err := legacyDB.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	expected := map[string][]string{
		"sourcebox_notes":    {"id", "content", "date", "state"},
		"sourcebox_todos":    {"id", "name", "state", "remark", "type", "category", "refs", "start", "end"},
		"sourcebox_commands": {"id", "cmd", "alias", "tags", "remark", "frequency", "create_time", "update_time"},
		"sourcebox_actions": {"id", "name", "icon", "action_index", "device", "type", "state", "category",
			"rating", "comments_json", "labels", "refs", "remark", "start_at", "end_at", "duration",
			"create_time", "update_time", "other_json"},
		"sourcebox_action_comments": {"id", "action_id", "content", "create_time"},
		"sourcebox_checklists": {"id", "action_id", "content", "first_value", "last_value", "current_value",
			"create_time", "update_time"},
		"sourcebox_habits": {"id", "category", "action_id", "note", "unit", "freq_num", "freq_den",
			"question", "target_value", "target_type", "create_time", "update_time"},
		"sourcebox_action_types":     {"id", "name", "type", "create_time"},
		"sourcebox_recommendations":  {"id", "data_id", "table_name", "create_time", "update_time", "deleted"},
		"sourcebox_tool_definitions": {"id", "description"},
		"sourcebox_tool_arguments":   {"tool_id", "key", "description", "default_value", "required", "demo"},
		"sourcebox_tool_events":      {"id", "source_json", "tool", "action", "success"},
		"sourcebox_habit_value_changes": {"checklist_id", "checklist_id_ref", "content", "first_value",
			"last_value", "current_value", "create_time", "update_time"},
	}
	for table, want := range expected {
		rows, err := s.db.Query("PRAGMA table_info(" + table + ")")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for rows.Next() {
			var cid, notNull, primaryKey int
			var name, kind string
			var defaultValue any
			if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultValue, &primaryKey); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			got = append(got, name)
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s columns = %v; want %v", table, got, want)
		}
	}
	var photoTables int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master
WHERE type='table' AND (name LIKE 'sourcebox_photo%' OR name='sourcebox_smart_albums')`).
		Scan(&photoTables); err != nil {
		t.Fatal(err)
	}
	if photoTables != 0 {
		t.Fatalf("obsolete photo tables remain after migration: %d", photoTables)
	}
	var oldCommandRecommendationTable int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master
WHERE type='table' AND name='sourcebox_command_recommendations'`).Scan(&oldCommandRecommendationTable); err != nil {
		t.Fatal(err)
	}
	if oldCommandRecommendationTable != 0 {
		t.Fatal("command recommendations must use sourcebox_recommendations")
	}
}

func TestSourceboxSnapshotWithoutNotesPreservesLocalNotes(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SaveSourceboxSnapshot(SourceboxSnapshot{
		Notes: []SourceboxNote{{ID: "local-note", Content: "keep me", State: "NORMAL"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSourceboxSnapshot(SourceboxSnapshot{}); err != nil {
		t.Fatal(err)
	}
	notes, err := s.ListSourceboxNotes(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].ID != "local-note" {
		t.Fatalf("unsynced notes were removed: %+v", notes)
	}
}

func TestDeletedRecommendationIsStoredButNotCountedAsActive(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SaveSourceboxSnapshot(SourceboxSnapshot{
		Recommendations: []SourceboxRecommendation{{
			ID: "recommend-deleted", DataID: "action-1", Table: "action_record", Deleted: true,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	counts, err := s.SourceboxCounts()
	if err != nil {
		t.Fatal(err)
	}
	if counts.Recommendations != 0 {
		t.Fatalf("deleted recommendations should not count as active: %d", counts.Recommendations)
	}
	var deleted int
	if err := s.db.QueryRow(`SELECT deleted FROM sourcebox_recommendations WHERE id=?`,
		"recommend-deleted").Scan(&deleted); err != nil {
		t.Fatal(err)
	}
	if deleted != 1 {
		t.Fatalf("deleted marker was not persisted: %d", deleted)
	}
}

func TestListRecommendedSourceboxActionIDsReturnsActiveActionRecommendations(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SaveSourceboxSnapshot(SourceboxSnapshot{
		Recommendations: []SourceboxRecommendation{
			{ID: "recommend-1", DataID: "action-1", Table: "action_record"},
			{ID: "recommend-2", DataID: "action-1", Table: "action_record"},
			{ID: "recommend-deleted", DataID: "action-2", Table: "action_record", Deleted: true},
			{ID: "recommend-other", DataID: "action-3", Table: "other_table"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	ids, err := s.ListRecommendedSourceboxActionIDs()
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "action-1" {
		t.Fatalf("recommended action IDs = %v, want [action-1]", ids)
	}
}

func TestSetAndListSourceboxCommandRecommendations(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.SetSourceboxCommandRecommended("command-1", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSourceboxCommandRecommended("command-1", true); err != nil {
		t.Fatal(err)
	}
	ids, err := s.ListRecommendedSourceboxCommandIDs()
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "command-1" {
		t.Fatalf("recommended command IDs = %v, want [command-1]", ids)
	}
	var tableName, dataID string
	if err := s.db.QueryRow(`SELECT table_name,data_id FROM sourcebox_recommendations
WHERE id='local-command-recommendation:command-1'`).Scan(&tableName, &dataID); err != nil {
		t.Fatal(err)
	}
	if tableName != "command_record" || dataID != "command-1" {
		t.Fatalf("command recommendation table/data = %q/%q", tableName, dataID)
	}

	if err := s.SetSourceboxCommandRecommended("command-1", false); err != nil {
		t.Fatal(err)
	}
	ids, err = s.ListRecommendedSourceboxCommandIDs()
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 0 {
		t.Fatalf("recommended command IDs after removal = %v, want none", ids)
	}
}

func TestFullRecommendationSyncPreservesLocalCommandRecommendations(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetSourceboxCommandRecommended("command-1", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSourceboxRecommendation(SourceboxRecommendation{
		ID: "server-recommendation", DataID: "action-1", Table: "action_record",
	}); err != nil {
		t.Fatal(err)
	}

	if err := s.ApplySourceboxSnapshot(SourceboxSnapshot{}, nil, map[string]bool{
		"recommendations": true,
	}, true); err != nil {
		t.Fatal(err)
	}
	commandIDs, err := s.ListRecommendedSourceboxCommandIDs()
	if err != nil {
		t.Fatal(err)
	}
	if len(commandIDs) != 1 || commandIDs[0] != "command-1" {
		t.Fatalf("command recommendations after full sync = %v", commandIDs)
	}
	actionIDs, err := s.ListRecommendedSourceboxActionIDs()
	if err != nil {
		t.Fatal(err)
	}
	if len(actionIDs) != 0 {
		t.Fatalf("stale server recommendations after full sync = %v", actionIDs)
	}
}

func TestMigratesLegacyCommandRecommendationTable(t *testing.T) {
	dataDir := t.TempDir()
	legacyDB, err := sql.Open("sqlite", filepath.Join(dataDir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacyDB.Exec(`CREATE TABLE sourcebox_command_recommendations(command_id TEXT PRIMARY KEY)`); err != nil {
		legacyDB.Close()
		t.Fatal(err)
	}
	if _, err := legacyDB.Exec(`INSERT INTO sourcebox_command_recommendations(command_id) VALUES('legacy-command')`); err != nil {
		legacyDB.Close()
		t.Fatal(err)
	}
	if err := legacyDB.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ids, err := s.ListRecommendedSourceboxCommandIDs()
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "legacy-command" {
		t.Fatalf("migrated command recommendations = %v", ids)
	}
}

func stringPointer(value string) *string { return &value }
