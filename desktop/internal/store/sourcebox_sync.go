package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

type SourceboxPendingChange struct {
	ID        int64
	Entity    string
	EntityID  string
	Operation string
	Action    *SourceboxAction
}

func (s *Store) SourceboxSyncCursors() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT dataset,synced_at FROM sourcebox_sync_state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cursors := make(map[string]string)
	for rows.Next() {
		var dataset, cursor string
		if err := rows.Scan(&dataset, &cursor); err != nil {
			return nil, err
		}
		cursors[dataset] = cursor
	}
	return cursors, rows.Err()
}

func (s *Store) SourceboxPendingChanges() ([]SourceboxPendingChange, error) {
	rows, err := s.db.Query(`SELECT id,entity,entity_id,operation
FROM sourcebox_pending_changes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	changes := make([]SourceboxPendingChange, 0)
	for rows.Next() {
		var change SourceboxPendingChange
		if err := rows.Scan(&change.ID, &change.Entity, &change.EntityID, &change.Operation); err != nil {
			rows.Close()
			return nil, err
		}
		changes = append(changes, change)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range changes {
		if changes[i].Entity != "action" {
			return nil, fmt.Errorf("unsupported pending entity %q", changes[i].Entity)
		}
		if changes[i].Operation == "save" {
			action, err := readPendingAction(s.db, changes[i].ID)
			if err != nil {
				return nil, err
			}
			changes[i].Action = &action
		}
	}
	return changes, nil
}

func (s *Store) EnqueueSourceboxActionSave(action SourceboxAction) error {
	if action.ID == "" || action.Name == "" || action.Type == "" {
		return errors.New("action ID, name, and type are required")
	}
	comments, err := json.Marshal(action.Comments)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`INSERT INTO sourcebox_pending_changes(entity,entity_id,operation)
VALUES('action',?,'save')`, action.ID)
	if err != nil {
		return err
	}
	pendingID, err := result.LastInsertId()
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO sourcebox_pending_actions
(pending_id,id,name,icon,action_index,device,type,state,category,rating,comments_json,labels,refs,remark,
start_at,end_at,duration,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		pendingID, action.ID, action.Name, action.Icon, action.Index, action.Device, action.Type, action.State,
		action.Category, action.Rating, string(comments), action.Labels, action.Refs, action.Remark,
		action.Start, action.End, action.Duration, action.CreateTime, action.UpdateTime)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) EnqueueSourceboxActionDelete(actionID string) error {
	if actionID == "" {
		return errors.New("action ID is required")
	}
	_, err := s.db.Exec(`INSERT INTO sourcebox_pending_changes(entity,entity_id,operation)
VALUES('action',?,'delete')`, actionID)
	return err
}

func (s *Store) GetSourceboxAction(actionID string) (SourceboxAction, error) {
	if actionID == "" {
		return SourceboxAction{}, errors.New("action ID is required")
	}
	changes, err := s.SourceboxPendingChanges()
	if err != nil {
		return SourceboxAction{}, err
	}
	for i := len(changes) - 1; i >= 0; i-- {
		change := changes[i]
		if change.EntityID != actionID {
			continue
		}
		if change.Operation == "delete" {
			return SourceboxAction{}, sql.ErrNoRows
		}
		if change.Action != nil {
			return *change.Action, nil
		}
	}
	return readSourceboxAction(s.db, actionID)
}

func (s *Store) CompleteSourceboxChange(change SourceboxPendingChange) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	switch {
	case change.Entity == "action" && change.Operation == "save":
		if change.Action == nil {
			return errors.New("pending action save is missing its action")
		}
		if err := upsertSourceboxAction(tx, *change.Action); err != nil {
			return err
		}
	case change.Entity == "action" && change.Operation == "delete":
		for _, table := range []string{
			"sourcebox_action_comments", "sourcebox_checklists", "sourcebox_habits",
		} {
			if _, err := tx.Exec("DELETE FROM "+table+" WHERE action_id=?", change.EntityID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM sourcebox_actions WHERE id=?`, change.EntityID); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported pending operation %s/%s", change.Entity, change.Operation)
	}
	if _, err := tx.Exec(`DELETE FROM sourcebox_pending_actions WHERE pending_id=?`, change.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM sourcebox_pending_changes WHERE id=?`, change.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) effectiveSourceboxActionSummaries() ([]SourceboxActionSummary, error) {
	rows, err := s.db.Query(`SELECT id,name,type,state,COALESCE(category,''),COALESCE(remark,''),
COALESCE(start_at,''),COALESCE(end_at,''),COALESCE(duration,0),COALESCE(start_at,create_time,'')
FROM sourcebox_actions`)
	if err != nil {
		return nil, err
	}
	actions := make(map[string]SourceboxActionSummary)
	sortKeys := make(map[string]string)
	for rows.Next() {
		var action SourceboxActionSummary
		var sortKey string
		if err := rows.Scan(&action.ID, &action.Name, &action.Type, &action.State, &action.Category,
			&action.Remark, &action.Start, &action.End, &action.Duration, &sortKey); err != nil {
			rows.Close()
			return nil, err
		}
		actions[action.ID] = action
		sortKeys[action.ID] = sortKey
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	pending, err := s.SourceboxPendingChanges()
	if err != nil {
		return nil, err
	}
	for _, change := range pending {
		switch change.Operation {
		case "delete":
			delete(actions, change.EntityID)
			delete(sortKeys, change.EntityID)
		case "save":
			if change.Action == nil {
				return nil, fmt.Errorf("pending action %d is missing its action", change.ID)
			}
			action := change.Action
			actions[action.ID] = SourceboxActionSummary{
				ID: action.ID, Name: action.Name, Type: action.Type, State: action.State,
				Category: derefString(action.Category), Remark: derefString(action.Remark),
				Start: derefString(action.Start), End: derefString(action.End),
				Duration: derefInt(action.Duration),
			}
			sortKeys[action.ID] = derefString(action.Start)
			if sortKeys[action.ID] == "" {
				sortKeys[action.ID] = derefString(action.CreateTime)
			}
		default:
			return nil, fmt.Errorf("unsupported pending operation action/%s", change.Operation)
		}
	}
	out := make([]SourceboxActionSummary, 0, len(actions))
	for _, action := range actions {
		out = append(out, action)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return sortKeys[out[i].ID] > sortKeys[out[j].ID]
	})
	return out, nil
}

func readPendingAction(db *sql.DB, pendingID int64) (SourceboxAction, error) {
	return scanSourceboxAction(db.QueryRow(`SELECT id,name,icon,action_index,device,type,state,category,rating,comments_json,labels,
refs,remark,start_at,end_at,duration,create_time,update_time
FROM sourcebox_pending_actions WHERE pending_id=?`, pendingID))
}

func readSourceboxAction(db *sql.DB, actionID string) (SourceboxAction, error) {
	return scanSourceboxAction(db.QueryRow(`SELECT id,name,icon,action_index,device,type,state,category,rating,comments_json,labels,
refs,remark,start_at,end_at,duration,create_time,update_time
FROM sourcebox_actions WHERE id=?`, actionID))
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSourceboxAction(row rowScanner) (SourceboxAction, error) {
	var action SourceboxAction
	var comments string
	var icon, index, device, category, labels, refs, remark, start, end, createTime, updateTime sql.NullString
	var rating, duration sql.NullInt64
	err := row.Scan(
		&action.ID, &action.Name, &icon, &index, &device, &action.Type, &action.State,
		&category, &rating, &comments, &labels, &refs, &remark, &start, &end, &duration,
		&createTime, &updateTime)
	if err != nil {
		return action, err
	}
	action.Icon = nullableString(icon)
	action.Index = nullableString(index)
	action.Device = nullableString(device)
	action.Category = nullableString(category)
	action.Rating = nullableInt(rating)
	action.Labels = nullableString(labels)
	action.Refs = nullableString(refs)
	action.Remark = nullableString(remark)
	action.Start = nullableString(start)
	action.End = nullableString(end)
	action.Duration = nullableInt(duration)
	action.CreateTime = nullableString(createTime)
	action.UpdateTime = nullableString(updateTime)
	if err := json.Unmarshal([]byte(comments), &action.Comments); err != nil {
		return action, fmt.Errorf("decode pending action comments: %w", err)
	}
	return action, nil
}

func upsertSourceboxAction(tx *sql.Tx, action SourceboxAction) error {
	comments, err := json.Marshal(action.Comments)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO sourcebox_actions
(id,name,icon,action_index,device,type,state,category,rating,comments_json,labels,refs,remark,start_at,end_at,
duration,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET name=excluded.name,icon=excluded.icon,action_index=excluded.action_index,
device=excluded.device,type=excluded.type,state=excluded.state,category=excluded.category,
rating=excluded.rating,comments_json=excluded.comments_json,labels=excluded.labels,refs=excluded.refs,
remark=excluded.remark,start_at=excluded.start_at,end_at=excluded.end_at,duration=excluded.duration,
create_time=excluded.create_time,update_time=excluded.update_time`,
		action.ID, action.Name, action.Icon, action.Index, action.Device, action.Type, action.State,
		action.Category, action.Rating, string(comments), action.Labels, action.Refs, action.Remark,
		action.Start, action.End, action.Duration, action.CreateTime, action.UpdateTime)
	return err
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func nullableInt(value sql.NullInt64) *int {
	if !value.Valid {
		return nil
	}
	result := int(value.Int64)
	return &result
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func derefInt(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
