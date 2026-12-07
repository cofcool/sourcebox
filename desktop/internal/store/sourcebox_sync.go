package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type SourceboxPendingChange struct {
	ID        int64
	Entity    string
	EntityID  string
	Operation string
	Action    *SourceboxAction
	Habit     *SourceboxHabit
	Comment   *SourceboxActionComment
	Checklist *SourceboxChecklist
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
		switch changes[i].Entity + "/" + changes[i].Operation {
		case "action/save", "action/habit-save":
			action, err := readPendingAction(s.db, changes[i].ID)
			if err != nil {
				return nil, err
			}
			changes[i].Action = &action
			if changes[i].Operation == "habit-save" {
				habit, err := readPendingHabit(s.db, changes[i].ID)
				if err != nil {
					return nil, err
				}
				changes[i].Habit = &habit
			}
		case "action/delete":
		case "action/habit-delete":
			action, err := readPendingAction(s.db, changes[i].ID)
			if err != nil {
				return nil, err
			}
			changes[i].Action = &action
		case "action/habit-value":
			checklist, err := readPendingChecklist(s.db, changes[i].ID)
			if err != nil {
				return nil, err
			}
			changes[i].Checklist = &checklist
		case "action-checklist/delete":
		case "action-comment/save":
			comment, err := readPendingActionComment(s.db, changes[i].ID)
			if err != nil {
				return nil, err
			}
			changes[i].Comment = &comment
		case "action-checklist/save":
			checklist, err := readPendingChecklist(s.db, changes[i].ID)
			if err != nil {
				return nil, err
			}
			changes[i].Checklist = &checklist
		default:
			return nil, fmt.Errorf(
				"unsupported pending operation %s/%s", changes[i].Entity, changes[i].Operation,
			)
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

func (s *Store) EnqueueSourceboxActionCommentSave(comment SourceboxActionComment) error {
	if comment.ID == "" || comment.ActionID == "" || comment.Content == "" {
		return errors.New("comment ID, action ID, and content are required")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`INSERT INTO sourcebox_pending_changes(entity,entity_id,operation)
VALUES('action-comment',?,'save')`, comment.ActionID)
	if err != nil {
		return err
	}
	pendingID, err := result.LastInsertId()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO sourcebox_pending_action_comments
(pending_id,id,action_id,content,create_time,update_time) VALUES(?,?,?,?,?,?)`,
		pendingID, comment.ID, comment.ActionID, comment.Content, comment.CreateTime, comment.UpdateTime); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO sourcebox_action_comments(id,action_id,content,create_time)
VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET action_id=excluded.action_id,
content=excluded.content,create_time=excluded.create_time`,
		comment.ID, comment.ActionID, comment.Content, comment.CreateTime); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) EnqueueSourceboxChecklistSave(checklist SourceboxChecklist) error {
	if checklist.ID == "" || checklist.ActionID == "" || checklist.Content == "" {
		return errors.New("checklist ID, action ID, and content are required")
	}
	if checklist.First > checklist.Current || checklist.Current > checklist.Last {
		return errors.New("checklist current value must be within its range")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`INSERT INTO sourcebox_pending_changes(entity,entity_id,operation)
VALUES('action-checklist',?,'save')`, checklist.ActionID)
	if err != nil {
		return err
	}
	pendingID, err := result.LastInsertId()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO sourcebox_pending_checklists
(pending_id,id,action_id,content,first_value,last_value,current_value,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?,?)`,
		pendingID, checklist.ID, checklist.ActionID, checklist.Content, checklist.First, checklist.Last,
		checklist.Current, checklist.CreateTime, checklist.UpdateTime); err != nil {
		return err
	}
	if err := upsertSourceboxChecklist(tx, checklist); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) EnqueueSourceboxChecklistDelete(checklistID string) error {
	if checklistID == "" {
		return errors.New("checklist ID is required")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO sourcebox_pending_changes(entity,entity_id,operation)
VALUES('action-checklist',?,'delete')`, checklistID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM sourcebox_checklists WHERE id=?`, checklistID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) EnqueueSourceboxHabitSave(record SourceboxHabitRecord) error {
	if record.Action.ID == "" || strings.TrimSpace(record.Action.Name) == "" ||
		record.Habit.Category == "" {
		return errors.New("habit action, name, and category are required")
	}
	if record.Habit.ID == nil {
		record.Habit.ID = &record.Action.ID
	}
	if record.Habit.ActionID == nil {
		record.Habit.ActionID = &record.Action.ID
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`INSERT INTO sourcebox_pending_changes(entity,entity_id,operation)
VALUES('action',?,'habit-save')`, record.Action.ID)
	if err != nil {
		return err
	}
	pendingID, err := result.LastInsertId()
	if err != nil {
		return err
	}
	if err := insertPendingSourceboxAction(tx, pendingID, record.Action); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO sourcebox_pending_habits
(pending_id,id,action_id,category,note,unit,freq_num,freq_den,question,target_value,target_type,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, pendingID, record.Habit.ID, record.Action.ID, record.Habit.Category,
		record.Habit.Note, record.Habit.Unit, record.Habit.FreqNum, record.Habit.FreqDen,
		record.Habit.Question, record.Habit.TargetValue, record.Habit.TargetType,
		record.Habit.CreateTime, record.Habit.UpdateTime); err != nil {
		return err
	}
	if err := upsertSourceboxAction(tx, record.Action); err != nil {
		return err
	}
	if err := upsertSourceboxHabit(tx, record.Habit, record.Action.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) EnqueueSourceboxHabitDelete(actionID string) error {
	action, err := s.GetSourceboxAction(actionID)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`INSERT INTO sourcebox_pending_changes(entity,entity_id,operation)
VALUES('action',?,'habit-delete')`, actionID)
	if err != nil {
		return err
	}
	pendingID, err := result.LastInsertId()
	if err != nil {
		return err
	}
	if err := insertPendingSourceboxAction(tx, pendingID, action); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) EnqueueSourceboxHabitValue(actionID string, value int) (SourceboxChecklist, error) {
	record, err := s.GetSourceboxHabitRecord(actionID)
	if err != nil {
		return SourceboxChecklist{}, err
	}
	if record.Habit.Category == "check" && value != 0 && value != 1 {
		return SourceboxChecklist{}, errors.New("check-in value must be 0 or 1")
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	today := now[:10]
	var existing *SourceboxChecklist
	for index := range record.Checklists {
		item := &record.Checklists[index]
		if item.CreateTime != nil && len(*item.CreateTime) >= 10 && (*item.CreateTime)[:10] == today {
			existing = item
			break
		}
	}
	id := fmt.Sprintf("%s:%s", actionID, today)
	createTime := now
	if existing != nil {
		id = existing.ID
		if existing.CreateTime != nil {
			createTime = *existing.CreateTime
		}
	}
	checklist := SourceboxChecklist{
		ID: id, ActionID: actionID, Content: fmt.Sprintf("%d-%d", valueOr(record.Habit.FreqNum, 1),
			valueOr(record.Habit.FreqDen, 1)), Last: 0, Current: value,
		CreateTime: &createTime, UpdateTime: &now,
	}
	tx, err := s.db.Begin()
	if err != nil {
		return SourceboxChecklist{}, err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`INSERT INTO sourcebox_pending_changes(entity,entity_id,operation)
VALUES('action',?,'habit-value')`, actionID)
	if err != nil {
		return SourceboxChecklist{}, err
	}
	pendingID, err := result.LastInsertId()
	if err != nil {
		return SourceboxChecklist{}, err
	}
	if err := insertPendingSourceboxChecklist(tx, pendingID, checklist); err != nil {
		return SourceboxChecklist{}, err
	}
	if err := upsertSourceboxChecklist(tx, checklist); err != nil {
		return SourceboxChecklist{}, err
	}
	if err := tx.Commit(); err != nil {
		return SourceboxChecklist{}, err
	}
	return checklist, nil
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
		if change.Entity != "action" || change.EntityID != actionID {
			continue
		}
		if change.Operation == "delete" || change.Operation == "habit-delete" {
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
	case change.Entity == "action" && change.Operation == "habit-save":
		if change.Action == nil || change.Habit == nil {
			return errors.New("pending habit save is missing its action or definition")
		}
		if err := upsertSourceboxAction(tx, *change.Action); err != nil {
			return err
		}
		if err := upsertSourceboxHabit(tx, *change.Habit, change.Action.ID); err != nil {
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
	case change.Entity == "action" && change.Operation == "habit-delete":
		for _, table := range []string{"sourcebox_checklists", "sourcebox_habits"} {
			if _, err := tx.Exec("DELETE FROM "+table+" WHERE action_id=?", change.EntityID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM sourcebox_actions WHERE id=?`, change.EntityID); err != nil {
			return err
		}
	case change.Entity == "action" && change.Operation == "habit-value":
		if change.Checklist == nil {
			return errors.New("pending habit value is missing its checklist")
		}
		if err := upsertSourceboxChecklist(tx, *change.Checklist); err != nil {
			return err
		}
	case change.Entity == "action-comment" && change.Operation == "save":
		if change.Comment == nil {
			return errors.New("pending action comment save is missing its comment")
		}
		comment := change.Comment
		if _, err := tx.Exec(`INSERT INTO sourcebox_action_comments(id,action_id,content,create_time)
VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET action_id=excluded.action_id,
content=excluded.content,create_time=excluded.create_time`,
			comment.ID, comment.ActionID, comment.Content, comment.CreateTime); err != nil {
			return err
		}
	case change.Entity == "action-checklist" && change.Operation == "save":
		if change.Checklist == nil {
			return errors.New("pending checklist save is missing its checklist")
		}
		if err := upsertSourceboxChecklist(tx, *change.Checklist); err != nil {
			return err
		}
	case change.Entity == "action-checklist" && change.Operation == "delete":
		if _, err := tx.Exec(`DELETE FROM sourcebox_checklists WHERE id=?`, change.EntityID); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported pending operation %s/%s", change.Entity, change.Operation)
	}
	for _, table := range []string{
		"sourcebox_pending_actions", "sourcebox_pending_habits",
		"sourcebox_pending_action_comments", "sourcebox_pending_checklists",
	} {
		if _, err := tx.Exec("DELETE FROM "+table+" WHERE pending_id=?", change.ID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM sourcebox_pending_changes WHERE id=?`, change.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) effectiveSourceboxActionSummaries() ([]SourceboxActionSummary, error) {
	rows, err := s.db.Query(`SELECT id,name,type,state,COALESCE(category,''),COALESCE(labels,''),COALESCE(remark,''),
COALESCE(start_at,''),COALESCE(end_at,''),COALESCE(duration,0),COALESCE(device,''),COALESCE(create_time,''),
COALESCE(start_at,create_time,'')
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
			&action.Labels, &action.Remark, &action.Start, &action.End, &action.Duration,
			&action.Device, &action.CreateTime, &sortKey); err != nil {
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
		if change.Entity != "action" {
			continue
		}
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
				Category: derefString(action.Category), Labels: derefString(action.Labels),
				Remark: derefString(action.Remark),
				Start:  derefString(action.Start), End: derefString(action.End),
				Duration: derefInt(action.Duration), Device: derefString(action.Device),
				CreateTime: derefString(action.CreateTime),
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

func readPendingHabit(db *sql.DB, pendingID int64) (SourceboxHabit, error) {
	var habit SourceboxHabit
	var id, actionID, note, unit, question, targetType, createTime, updateTime sql.NullString
	var freqNum, freqDen, targetValue sql.NullInt64
	err := db.QueryRow(`SELECT id,action_id,category,note,unit,freq_num,freq_den,question,target_value,target_type,
create_time,update_time FROM sourcebox_pending_habits WHERE pending_id=?`, pendingID).Scan(
		&id, &actionID, &habit.Category, &note, &unit, &freqNum, &freqDen, &question,
		&targetValue, &targetType, &createTime, &updateTime)
	if err != nil {
		return habit, err
	}
	habit.ID, habit.ActionID = nullableString(id), nullableString(actionID)
	habit.Note, habit.Unit, habit.Question = nullableString(note), nullableString(unit), nullableString(question)
	habit.TargetType, habit.CreateTime, habit.UpdateTime = nullableString(targetType),
		nullableString(createTime), nullableString(updateTime)
	habit.FreqNum, habit.FreqDen, habit.TargetValue = nullableInt(freqNum), nullableInt(freqDen), nullableInt(targetValue)
	return habit, nil
}

func readPendingActionComment(db *sql.DB, pendingID int64) (SourceboxActionComment, error) {
	var comment SourceboxActionComment
	var createTime, updateTime sql.NullString
	err := db.QueryRow(`SELECT id,action_id,content,create_time,update_time
FROM sourcebox_pending_action_comments WHERE pending_id=?`, pendingID).
		Scan(&comment.ID, &comment.ActionID, &comment.Content, &createTime, &updateTime)
	if err != nil {
		return comment, err
	}
	comment.CreateTime = nullableString(createTime)
	comment.UpdateTime = nullableString(updateTime)
	return comment, nil
}

func readPendingChecklist(db *sql.DB, pendingID int64) (SourceboxChecklist, error) {
	var checklist SourceboxChecklist
	var createTime, updateTime sql.NullString
	err := db.QueryRow(`SELECT id,action_id,content,first_value,last_value,current_value,create_time,update_time
FROM sourcebox_pending_checklists WHERE pending_id=?`, pendingID).
		Scan(&checklist.ID, &checklist.ActionID, &checklist.Content, &checklist.First,
			&checklist.Last, &checklist.Current, &createTime, &updateTime)
	if err != nil {
		return checklist, err
	}
	checklist.CreateTime = nullableString(createTime)
	checklist.UpdateTime = nullableString(updateTime)
	return checklist, nil
}

func insertPendingSourceboxAction(tx *sql.Tx, pendingID int64, action SourceboxAction) error {
	comments, err := json.Marshal(action.Comments)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO sourcebox_pending_actions
(pending_id,id,name,icon,action_index,device,type,state,category,rating,comments_json,labels,refs,remark,
start_at,end_at,duration,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		pendingID, action.ID, action.Name, action.Icon, action.Index, action.Device, action.Type,
		action.State, action.Category, action.Rating, string(comments), action.Labels, action.Refs,
		action.Remark, action.Start, action.End, action.Duration, action.CreateTime, action.UpdateTime)
	return err
}

func insertPendingSourceboxChecklist(tx *sql.Tx, pendingID int64, checklist SourceboxChecklist) error {
	_, err := tx.Exec(`INSERT INTO sourcebox_pending_checklists
(pending_id,id,action_id,content,first_value,last_value,current_value,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?,?)`, pendingID, checklist.ID, checklist.ActionID, checklist.Content,
		checklist.First, checklist.Last, checklist.Current, checklist.CreateTime, checklist.UpdateTime)
	return err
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

func upsertSourceboxHabit(tx *sql.Tx, habit SourceboxHabit, actionID string) error {
	if habit.ID == nil {
		habit.ID = &actionID
	}
	if habit.ActionID == nil {
		habit.ActionID = &actionID
	}
	_, err := tx.Exec(`INSERT INTO sourcebox_habits
(id,category,action_id,note,unit,freq_num,freq_den,question,target_value,target_type,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id,action_id) DO UPDATE SET category=excluded.category,note=excluded.note,unit=excluded.unit,
freq_num=excluded.freq_num,freq_den=excluded.freq_den,question=excluded.question,
target_value=excluded.target_value,target_type=excluded.target_type,
create_time=excluded.create_time,update_time=excluded.update_time`,
		habit.ID, habit.Category, actionID, habit.Note, habit.Unit, habit.FreqNum, habit.FreqDen,
		habit.Question, habit.TargetValue, habit.TargetType, habit.CreateTime, habit.UpdateTime)
	return err
}

func upsertSourceboxChecklist(tx *sql.Tx, checklist SourceboxChecklist) error {
	_, err := tx.Exec(`INSERT INTO sourcebox_checklists
(id,action_id,content,first_value,last_value,current_value,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET action_id=excluded.action_id,content=excluded.content,
first_value=excluded.first_value,last_value=excluded.last_value,
current_value=excluded.current_value,update_time=excluded.update_time`,
		checklist.ID, checklist.ActionID, checklist.Content, checklist.First, checklist.Last,
		checklist.Current, checklist.CreateTime, checklist.UpdateTime)
	return err
}

func valueOr(value *int, fallback int) int {
	if value == nil {
		return fallback
	}
	return *value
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
