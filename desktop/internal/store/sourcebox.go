package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type SourceboxNote struct {
	ID      string  `json:"id"`
	Content string  `json:"content"`
	Date    *string `json:"date"`
	State   string  `json:"state"`
}

type SourceboxTodo struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	State    string  `json:"state"`
	Remark   *string `json:"remark"`
	Type     string  `json:"type"`
	Category *string `json:"category"`
	Refs     *string `json:"refs"`
	Start    *string `json:"start"`
	End      *string `json:"end"`
}

type SourceboxCommand struct {
	ID         *string  `json:"id"`
	Cmd        string   `json:"cmd"`
	Alias      *string  `json:"alias"`
	Tags       []string `json:"tags"`
	Remark     *string  `json:"remark"`
	Frequency  *int     `json:"frequency"`
	CreateTime *string  `json:"createTime"`
	UpdateTime *string  `json:"updateTime"`
}

func (c *SourceboxCommand) UnmarshalJSON(data []byte) error {
	type commandFields SourceboxCommand
	var fields struct {
		*commandFields
		Tags json.RawMessage `json:"tags"`
	}
	fields.commandFields = (*commandFields)(c)
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if len(fields.Tags) == 0 || string(fields.Tags) == "null" {
		c.Tags = nil
		return nil
	}
	if fields.Tags[0] == '"' {
		var csvTags string
		if err := json.Unmarshal(fields.Tags, &csvTags); err != nil {
			return err
		}
		c.Tags = splitCommandTags(csvTags)
		return nil
	}
	if err := json.Unmarshal(fields.Tags, &c.Tags); err != nil {
		return fmt.Errorf("decode command tags: %w", err)
	}
	return nil
}

func splitCommandTags(tags string) []string {
	if strings.TrimSpace(tags) == "" {
		return nil
	}
	parts := strings.Split(tags, ",")
	result := make([]string, 0, len(parts))
	for _, tag := range parts {
		if tag = strings.TrimSpace(tag); tag != "" {
			result = append(result, tag)
		}
	}
	return result
}

type SourceboxAction struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Icon       *string  `json:"icon"`
	Index      *string  `json:"index"`
	Device     *string  `json:"device"`
	Type       string   `json:"type"`
	State      string   `json:"state"`
	Category   *string  `json:"category"`
	Rating     *int     `json:"rating"`
	Comments   []string `json:"comments"`
	Labels     *string  `json:"labels"`
	Refs       *string  `json:"refs"`
	Remark     *string  `json:"remark"`
	Start      *string  `json:"start"`
	End        *string  `json:"end"`
	Duration   *int     `json:"duration"`
	CreateTime *string  `json:"createTime"`
	UpdateTime *string  `json:"updateTime"`
}

type SourceboxActionComment struct {
	ID         string  `json:"id"`
	ActionID   string  `json:"actionId"`
	Content    string  `json:"content"`
	CreateTime *string `json:"createTime"`
	UpdateTime *string `json:"updateTime"`
}

type SourceboxChecklist struct {
	ID         string  `json:"id"`
	ActionID   string  `json:"actionId"`
	Content    string  `json:"content"`
	First      int     `json:"first"`
	Last       int     `json:"last"`
	Current    int     `json:"current"`
	CreateTime *string `json:"createTime"`
	UpdateTime *string `json:"updateTime"`
}

type SourceboxHabit struct {
	ID          *string `json:"id"`
	ActionID    *string `json:"actionId"`
	Category    string  `json:"category"`
	Note        *string `json:"note"`
	Unit        *string `json:"unit"`
	FreqNum     *int    `json:"freqNum"`
	FreqDen     *int    `json:"freqDen"`
	Question    *string `json:"question"`
	TargetValue *int    `json:"targetValue"`
	TargetType  *string `json:"targetType"`
	CreateTime  *string `json:"createTime"`
	UpdateTime  *string `json:"updateTime"`
}

type SourceboxHabitRecord struct {
	Action     SourceboxAction      `json:"action"`
	Habit      SourceboxHabit       `json:"habit"`
	Checklists []SourceboxChecklist `json:"checkLists"`
}

type SourceboxActionType struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Type       string  `json:"type"`
	CreateTime *string `json:"createTime"`
}

type SourceboxRecommendation struct {
	ID         string  `json:"id"`
	DataID     string  `json:"dataId"`
	Table      string  `json:"table"`
	CreateTime *string `json:"createTime"`
	UpdateTime *string `json:"updateTime"`
	Deleted    bool    `json:"deleted"`
}

type SourceboxExport struct {
	Record     SourceboxAction          `json:"record"`
	Comments   []SourceboxActionComment `json:"comments"`
	Checklists []SourceboxChecklist     `json:"checklists"`
	Other      json.RawMessage          `json:"other"`
	Habit      *SourceboxHabit          `json:"habit"`
}

type SourceboxSnapshot struct {
	Actions         []SourceboxExport         `json:"actions"`
	Notes           []SourceboxNote           `json:"notes"`
	Commands        []SourceboxCommand        `json:"commands"`
	ActionTypes     []SourceboxActionType     `json:"actionTypes"`
	ActionTypeState string                    `json:"actionTypeStates"`
	Recommendations []SourceboxRecommendation `json:"recommendations"`
}

type SourceboxCounts struct {
	Actions         int `json:"actions"`
	Notes           int `json:"notes"`
	Todos           int `json:"todos"`
	Tasks           int `json:"tasks"`
	Books           int `json:"books"`
	Commands        int `json:"commands"`
	Comments        int `json:"comments"`
	Checklists      int `json:"checklists"`
	Habits          int `json:"habits"`
	ActionTypes     int `json:"actionTypes"`
	Recommendations int `json:"recommendations"`
}

type SourceboxActionSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	State      string `json:"state"`
	Category   string `json:"category"`
	Labels     string `json:"labels"`
	Remark     string `json:"remark"`
	Start      string `json:"start"`
	End        string `json:"end"`
	Duration   int    `json:"duration"`
	Device     string `json:"device"`
	CreateTime string `json:"createTime"`
}

func (s *Store) SaveSourceboxSnapshot(snapshot SourceboxSnapshot) error {
	return s.ApplySourceboxSnapshot(snapshot, nil, nil, true)
}

func (s *Store) ApplySourceboxSnapshot(
	snapshot SourceboxSnapshot,
	syncedAt map[string]string,
	fullDatasets map[string]bool,
	forceFull bool,
) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if forceFull || fullDatasets["actions"] {
		for _, table := range []string{
			"sourcebox_actions", "sourcebox_action_comments", "sourcebox_checklists", "sourcebox_habits",
		} {
			if _, err := tx.Exec("DELETE FROM " + table); err != nil {
				return err
			}
		}
	}
	if forceFull || fullDatasets["commands"] {
		if _, err := tx.Exec(`DELETE FROM sourcebox_commands`); err != nil {
			return err
		}
	}
	if forceFull || fullDatasets["recommendations"] {
		if _, err := tx.Exec(`DELETE FROM sourcebox_recommendations WHERE table_name!='command_record'`); err != nil {
			return err
		}
	}
	if snapshot.Notes != nil {
		if _, err := tx.Exec(`DELETE FROM sourcebox_notes`); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM sourcebox_action_types`); err != nil {
		return err
	}
	for _, exported := range snapshot.Actions {
		if err := insertAction(tx, exported); err != nil {
			return err
		}
	}
	for _, n := range snapshot.Notes {
		if _, err := tx.Exec(`INSERT INTO sourcebox_notes(id,content,date,state) VALUES(?,?,?,?)`,
			n.ID, n.Content, n.Date, n.State); err != nil {
			return err
		}
	}
	for _, command := range snapshot.Commands {
		tags := strings.Join(command.Tags, ",")
		if _, err := tx.Exec(`INSERT INTO sourcebox_commands
(id,cmd,alias,tags,remark,frequency,create_time,update_time) VALUES(?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET cmd=excluded.cmd,alias=excluded.alias,tags=excluded.tags,
remark=excluded.remark,frequency=excluded.frequency,create_time=excluded.create_time,update_time=excluded.update_time`,
			command.ID, command.Cmd, command.Alias, tags, command.Remark,
			command.Frequency, command.CreateTime, command.UpdateTime); err != nil {
			return err
		}
	}
	for _, actionType := range snapshot.ActionTypes {
		if _, err := tx.Exec(`INSERT INTO sourcebox_action_types(id,name,type,create_time) VALUES(?,?,?,?)`,
			actionType.ID, actionType.Name, actionType.Type, actionType.CreateTime); err != nil {
			return err
		}
	}
	for _, recommendation := range snapshot.Recommendations {
		if _, err := tx.Exec(`INSERT INTO sourcebox_recommendations(id,data_id,table_name,create_time,update_time,deleted)
VALUES(?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET data_id=excluded.data_id,table_name=excluded.table_name,
create_time=excluded.create_time,update_time=excluded.update_time,deleted=excluded.deleted`,
			recommendation.ID, recommendation.DataID, recommendation.Table,
			recommendation.CreateTime, recommendation.UpdateTime, recommendation.Deleted); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO sourcebox_metadata(key,value) VALUES('action_type_states',?)
ON CONFLICT(key) DO UPDATE SET value=excluded.value`, snapshot.ActionTypeState); err != nil {
		return err
	}
	for dataset, cursor := range syncedAt {
		if cursor == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO sourcebox_sync_state(dataset,synced_at) VALUES(?,?)
ON CONFLICT(dataset) DO UPDATE SET synced_at=excluded.synced_at`, dataset, cursor); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertAction(tx *sql.Tx, exported SourceboxExport) error {
	action := exported.Record
	comments, err := json.Marshal(action.Comments)
	if err != nil {
		return err
	}
	var other any
	if len(exported.Other) > 0 {
		other = string(exported.Other)
	}
	_, err = tx.Exec(`INSERT INTO sourcebox_actions
(id,name,icon,action_index,device,type,state,category,rating,comments_json,labels,refs,remark,start_at,end_at,
duration,create_time,update_time,other_json)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET name=excluded.name,icon=excluded.icon,action_index=excluded.action_index,
device=excluded.device,type=excluded.type,state=excluded.state,category=excluded.category,
rating=excluded.rating,comments_json=excluded.comments_json,labels=excluded.labels,refs=excluded.refs,
remark=excluded.remark,start_at=excluded.start_at,end_at=excluded.end_at,duration=excluded.duration,
create_time=excluded.create_time,update_time=excluded.update_time,other_json=excluded.other_json`,
		action.ID, action.Name, action.Icon, action.Index, action.Device, action.Type, action.State,
		action.Category, action.Rating, string(comments), action.Labels, action.Refs, action.Remark,
		action.Start, action.End, action.Duration, action.CreateTime, action.UpdateTime, other)
	if err != nil {
		return err
	}
	for _, table := range []string{"sourcebox_action_comments", "sourcebox_checklists", "sourcebox_habits"} {
		if _, err := tx.Exec("DELETE FROM "+table+" WHERE action_id=?", action.ID); err != nil {
			return err
		}
	}
	for _, comment := range exported.Comments {
		if _, err := tx.Exec(`INSERT INTO sourcebox_action_comments(id,action_id,content,create_time)
VALUES(?,?,?,?)`, comment.ID, comment.ActionID, comment.Content, comment.CreateTime); err != nil {
			return err
		}
	}
	for _, checklist := range exported.Checklists {
		if _, err := tx.Exec(`INSERT INTO sourcebox_checklists
(id,action_id,content,first_value,last_value,current_value,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?)`, checklist.ID, checklist.ActionID, checklist.Content, checklist.First,
			checklist.Last, checklist.Current, checklist.CreateTime, checklist.UpdateTime); err != nil {
			return err
		}
	}
	if habit := exported.Habit; habit != nil {
		if _, err := tx.Exec(`INSERT INTO sourcebox_habits
(id,category,action_id,note,unit,freq_num,freq_den,question,target_value,target_type,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, habit.ID, habit.Category, habit.ActionID, habit.Note, habit.Unit,
			habit.FreqNum, habit.FreqDen, habit.Question, habit.TargetValue, habit.TargetType,
			habit.CreateTime, habit.UpdateTime); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SaveSourceboxAction(action SourceboxAction) error {
	comments, err := json.Marshal(action.Comments)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO sourcebox_actions
(id,name,icon,action_index,device,type,state,category,rating,comments_json,labels,refs,remark,start_at,end_at,
duration,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
 name=excluded.name, icon=excluded.icon, action_index=excluded.action_index, device=excluded.device,
 type=excluded.type, state=excluded.state, category=excluded.category, rating=excluded.rating,
 comments_json=excluded.comments_json, labels=excluded.labels, refs=excluded.refs, remark=excluded.remark,
 start_at=excluded.start_at, end_at=excluded.end_at, duration=excluded.duration,
 update_time=excluded.update_time`,
		action.ID, action.Name, action.Icon, action.Index, action.Device, action.Type, action.State,
		action.Category, action.Rating, string(comments), action.Labels, action.Refs, action.Remark,
		action.Start, action.End, action.Duration, action.CreateTime, action.UpdateTime)
	return err
}

func (s *Store) SaveSourceboxChecklist(checklist SourceboxChecklist) error {
	_, err := s.db.Exec(`INSERT INTO sourcebox_checklists
(id,action_id,content,first_value,last_value,current_value,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
 action_id=excluded.action_id, content=excluded.content, first_value=excluded.first_value,
 last_value=excluded.last_value, current_value=excluded.current_value, update_time=excluded.update_time`,
		checklist.ID, checklist.ActionID, checklist.Content, checklist.First, checklist.Last,
		checklist.Current, checklist.CreateTime, checklist.UpdateTime)
	return err
}

func (s *Store) ListSourceboxActionComments(actionID string) ([]SourceboxActionComment, error) {
	rows, err := s.db.Query(`SELECT id,action_id,content,create_time
FROM sourcebox_action_comments WHERE action_id=? ORDER BY create_time,id`, actionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	comments := make([]SourceboxActionComment, 0)
	for rows.Next() {
		var comment SourceboxActionComment
		if err := rows.Scan(&comment.ID, &comment.ActionID, &comment.Content, &comment.CreateTime); err != nil {
			return nil, err
		}
		comments = append(comments, comment)
	}
	return comments, rows.Err()
}

func (s *Store) ListSourceboxChecklists(actionID string) ([]SourceboxChecklist, error) {
	rows, err := s.db.Query(`SELECT id,action_id,content,first_value,last_value,current_value,create_time,update_time
FROM sourcebox_checklists WHERE action_id=? ORDER BY first_value,create_time,id`, actionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	checklists := make([]SourceboxChecklist, 0)
	for rows.Next() {
		var checklist SourceboxChecklist
		if err := rows.Scan(&checklist.ID, &checklist.ActionID, &checklist.Content, &checklist.First,
			&checklist.Last, &checklist.Current, &checklist.CreateTime, &checklist.UpdateTime); err != nil {
			return nil, err
		}
		checklists = append(checklists, checklist)
	}
	return checklists, rows.Err()
}

func (s *Store) SourceboxCounts() (SourceboxCounts, error) {
	var counts SourceboxCounts
	actions, err := s.effectiveSourceboxActionSummaries()
	if err != nil {
		return counts, fmt.Errorf("count local actions: %w", err)
	}
	counts.Actions = len(actions)
	for _, action := range actions {
		switch action.Type {
		case "todo":
			counts.Todos++
		case "record":
			counts.Tasks++
		case "book":
			counts.Books++
		case "habit":
			counts.Habits++
		}
	}
	var legacyTodos int
	queries := []struct {
		query string
		dest  *int
	}{
		{"SELECT COUNT(*) FROM sourcebox_notes", &counts.Notes},
		{"SELECT COUNT(*) FROM sourcebox_todos", &legacyTodos},
		{"SELECT COUNT(*) FROM sourcebox_commands", &counts.Commands},
		{"SELECT COUNT(*) FROM sourcebox_action_comments", &counts.Comments},
		{"SELECT COUNT(*) FROM sourcebox_checklists", &counts.Checklists},
		{"SELECT COUNT(*) FROM sourcebox_action_types", &counts.ActionTypes},
		{"SELECT COUNT(*) FROM sourcebox_recommendations WHERE deleted = 0", &counts.Recommendations},
	}
	for _, query := range queries {
		if err := s.db.QueryRow(query.query).Scan(query.dest); err != nil {
			return counts, fmt.Errorf("count local data: %w", err)
		}
	}
	counts.Todos += legacyTodos
	return counts, nil
}

func (s *Store) ListSourceboxActions(actionType string, limit int) ([]SourceboxActionSummary, error) {
	if limit < 0 || limit > 500 {
		limit = 100
	}
	actions, _, err := s.SearchSourceboxActions(SourceboxActionSearchFilters{
		Type: actionType, SortField: "start", SortFallbackToCreateTime: true,
	}, limit, 0)
	return actions, err
}

func (s *Store) ListRecommendedSourceboxActionIDs() ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT data_id FROM sourcebox_recommendations
WHERE table_name='action_record' AND deleted=0 ORDER BY data_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) SaveSourceboxRecommendation(recommendation SourceboxRecommendation) error {
	if recommendation.ID == "" || recommendation.DataID == "" || recommendation.Table == "" {
		return fmt.Errorf("recommendation ID, data ID, and table are required")
	}
	_, err := s.db.Exec(`INSERT INTO sourcebox_recommendations
(id,data_id,table_name,create_time,update_time,deleted) VALUES(?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET data_id=excluded.data_id, table_name=excluded.table_name,
create_time=excluded.create_time, update_time=excluded.update_time, deleted=excluded.deleted`,
		recommendation.ID, recommendation.DataID, recommendation.Table,
		recommendation.CreateTime, recommendation.UpdateTime, recommendation.Deleted)
	return err
}

func (s *Store) SetSourceboxCommandRecommended(commandID string, recommended bool) error {
	if strings.TrimSpace(commandID) == "" {
		return fmt.Errorf("command ID is required")
	}
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	deleted := 1
	if recommended {
		deleted = 0
	}
	_, err := s.db.Exec(`INSERT INTO sourcebox_recommendations
(id,data_id,table_name,create_time,update_time,deleted) VALUES(?,?,'command_record',?,?,?)
ON CONFLICT(id) DO UPDATE SET data_id=excluded.data_id,table_name=excluded.table_name,
update_time=excluded.update_time,deleted=excluded.deleted`,
		"local-command-recommendation:"+commandID, commandID, now, now, deleted)
	return err
}

func (s *Store) ListRecommendedSourceboxCommandIDs() ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT data_id FROM sourcebox_recommendations
WHERE table_name='command_record' AND deleted=0 ORDER BY data_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) ListSourceboxNotes(limit int) ([]SourceboxNote, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT id,content,date,state FROM sourcebox_notes ORDER BY date DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SourceboxNote, 0)
	for rows.Next() {
		var note SourceboxNote
		if err := rows.Scan(&note.ID, &note.Content, &note.Date, &note.State); err != nil {
			return nil, err
		}
		out = append(out, note)
	}
	return out, rows.Err()
}

func (s *Store) ListSourceboxCommands() ([]SourceboxCommand, error) {
	rows, err := s.db.Query(`SELECT id,cmd,alias,tags,remark,frequency,create_time,update_time
FROM sourcebox_commands ORDER BY COALESCE(create_time,'') DESC,id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SourceboxCommand, 0)
	for rows.Next() {
		var command SourceboxCommand
		var id, alias, remark, createTime, updateTime sql.NullString
		var tags string
		var frequency sql.NullInt64
		if err := rows.Scan(&id, &command.Cmd, &alias, &tags, &remark, &frequency, &createTime, &updateTime); err != nil {
			return nil, err
		}
		command.ID = nullableString(id)
		command.Alias = nullableString(alias)
		command.Remark = nullableString(remark)
		command.CreateTime = nullableString(createTime)
		command.UpdateTime = nullableString(updateTime)
		if frequency.Valid {
			value := int(frequency.Int64)
			command.Frequency = &value
		}
		command.Tags = splitCommandTags(tags)
		out = append(out, command)
	}
	return out, rows.Err()
}

func (s *Store) SaveSourceboxCommand(command SourceboxCommand) error {
	if command.ID == nil || *command.ID == "" {
		return fmt.Errorf("Sourcebox command ID is required")
	}
	tags := strings.Join(command.Tags, ",")
	_, err := s.db.Exec(`INSERT INTO sourcebox_commands
(id,cmd,alias,tags,remark,frequency,create_time,update_time) VALUES(?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET cmd=excluded.cmd,alias=excluded.alias,tags=excluded.tags,
remark=excluded.remark,frequency=excluded.frequency,create_time=excluded.create_time,
update_time=excluded.update_time`,
		command.ID, command.Cmd, command.Alias, tags, command.Remark,
		command.Frequency, command.CreateTime, command.UpdateTime)
	return err
}
