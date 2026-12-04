package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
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

type SourceboxPhotoAlbum struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Type         string  `json:"type"`
	SourceRoots  string  `json:"sourceRoots"`
	Recursive    bool    `json:"recursive"`
	CoverPhotoID *string `json:"coverPhotoId"`
	Status       string  `json:"status"`
	CreateTime   *string `json:"createTime"`
	UpdateTime   *string `json:"updateTime"`
}

type SourceboxPhoto struct {
	ID             string  `json:"id"`
	AlbumID        string  `json:"albumId"`
	FileName       string  `json:"fileName"`
	RelativePath   string  `json:"relativePath"`
	SourcePath     string  `json:"sourcePath"`
	MimeType       *string `json:"mimeType"`
	SHA256         string  `json:"sha256"`
	Size           int64   `json:"size"`
	Width          *int    `json:"width"`
	Height         *int    `json:"height"`
	TakenAt        *string `json:"takenAt"`
	MetadataStatus string  `json:"metadataStatus"`
	MetadataJSON   *string `json:"metadataJson"`
	Status         string  `json:"status"`
	TrashedAt      *string `json:"trashedAt"`
	CreateTime     *string `json:"createTime"`
	UpdateTime     *string `json:"updateTime"`
}

type SourceboxSmartAlbum struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	MatchType  string  `json:"matchType"`
	RulesJSON  string  `json:"rulesJson"`
	Enabled    bool    `json:"enabled"`
	CreateTime *string `json:"createTime"`
	UpdateTime *string `json:"updateTime"`
}

type SourceboxBackupJob struct {
	JobID           string  `json:"jobId"`
	Status          string  `json:"status"`
	AlbumID         string  `json:"albumId"`
	SourceDirectory *string `json:"sourceDirectory"`
	Total           int     `json:"total"`
	Completed       int     `json:"completed"`
	Failed          int     `json:"failed"`
	Error           *string `json:"error"`
}

type SourceboxBackupConfig struct {
	SourceURI   string `json:"sourceUri"`
	AlbumID     string `json:"albumId"`
	WiFiOnly    bool   `json:"wifiOnly"`
	AutoEnabled bool   `json:"autoEnabled"`
}

type SourceboxExport struct {
	Record     SourceboxAction          `json:"record"`
	Comments   []SourceboxActionComment `json:"comments"`
	Checklists []SourceboxChecklist     `json:"checklists"`
	Other      json.RawMessage          `json:"other"`
	Habit      *SourceboxHabit          `json:"habit"`
}

type SourceboxPhotoExport struct {
	Albums      []SourceboxPhotoAlbum `json:"albums"`
	Photos      []SourceboxPhoto      `json:"photos"`
	SmartAlbums []SourceboxSmartAlbum `json:"smartAlbums"`
}

type SourceboxSnapshot struct {
	Actions         []SourceboxExport         `json:"actions"`
	Notes           []SourceboxNote           `json:"notes"`
	Commands        []SourceboxCommand        `json:"commands"`
	ActionTypes     []SourceboxActionType     `json:"actionTypes"`
	ActionTypeState string                    `json:"actionTypeStates"`
	Recommendations []SourceboxRecommendation `json:"recommendations"`
	Photos          SourceboxPhotoExport      `json:"photos"`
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
	PhotoAlbums     int `json:"photoAlbums"`
	Photos          int `json:"photos"`
	SmartAlbums     int `json:"smartAlbums"`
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

type SourceboxPhotoSummary struct {
	ID           string `json:"id"`
	AlbumID      string `json:"albumId"`
	FileName     string `json:"fileName"`
	RelativePath string `json:"relativePath"`
	Status       string `json:"status"`
	TakenAt      string `json:"takenAt"`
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
		if _, err := tx.Exec(`DELETE FROM sourcebox_recommendations`); err != nil {
			return err
		}
	}
	if forceFull || fullDatasets["photos"] {
		for _, table := range []string{
			"sourcebox_photo_albums", "sourcebox_photos", "sourcebox_smart_albums",
		} {
			if _, err := tx.Exec("DELETE FROM " + table); err != nil {
				return err
			}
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
		tags := command.Tags
		if tags == nil {
			tags = []string{}
		}
		tagsJSON, err := json.Marshal(tags)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO sourcebox_commands
(id,cmd,alias,tags_json,remark,frequency,create_time,update_time) VALUES(?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET cmd=excluded.cmd,alias=excluded.alias,tags_json=excluded.tags_json,
remark=excluded.remark,frequency=excluded.frequency,create_time=excluded.create_time,update_time=excluded.update_time`,
			command.ID, command.Cmd, command.Alias, string(tagsJSON), command.Remark,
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
	for _, album := range snapshot.Photos.Albums {
		if _, err := tx.Exec(`INSERT INTO sourcebox_photo_albums
(id,name,type,source_roots,recursive,cover_photo_id,status,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET name=excluded.name,type=excluded.type,source_roots=excluded.source_roots,
recursive=excluded.recursive,cover_photo_id=excluded.cover_photo_id,status=excluded.status,
create_time=excluded.create_time,update_time=excluded.update_time`,
			album.ID, album.Name, album.Type, album.SourceRoots, album.Recursive,
			album.CoverPhotoID, album.Status, album.CreateTime, album.UpdateTime); err != nil {
			return err
		}
	}
	for _, photo := range snapshot.Photos.Photos {
		if _, err := tx.Exec(`INSERT INTO sourcebox_photos
(id,album_id,file_name,relative_path,source_path,mime_type,sha256,size,width,height,taken_at,
metadata_status,metadata_json,status,trashed_at,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET album_id=excluded.album_id,file_name=excluded.file_name,
relative_path=excluded.relative_path,source_path=excluded.source_path,mime_type=excluded.mime_type,
sha256=excluded.sha256,size=excluded.size,width=excluded.width,height=excluded.height,
taken_at=excluded.taken_at,metadata_status=excluded.metadata_status,metadata_json=excluded.metadata_json,
status=excluded.status,trashed_at=excluded.trashed_at,create_time=excluded.create_time,
update_time=excluded.update_time`,
			photo.ID, photo.AlbumID, photo.FileName, photo.RelativePath,
			photo.SourcePath, photo.MimeType, photo.SHA256, photo.Size, photo.Width, photo.Height,
			photo.TakenAt, photo.MetadataStatus, photo.MetadataJSON, photo.Status, photo.TrashedAt,
			photo.CreateTime, photo.UpdateTime); err != nil {
			return err
		}
	}
	for _, album := range snapshot.Photos.SmartAlbums {
		if _, err := tx.Exec(`INSERT INTO sourcebox_smart_albums
(id,name,match_type,rules_json,enabled,create_time,update_time) VALUES(?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET name=excluded.name,match_type=excluded.match_type,
rules_json=excluded.rules_json,enabled=excluded.enabled,create_time=excluded.create_time,
update_time=excluded.update_time`,
			album.ID, album.Name, album.MatchType, album.RulesJSON, album.Enabled,
			album.CreateTime, album.UpdateTime); err != nil {
			return err
		}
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
		{"SELECT COUNT(*) FROM sourcebox_photo_albums", &counts.PhotoAlbums},
		{"SELECT COUNT(*) FROM sourcebox_photos", &counts.Photos},
		{"SELECT COUNT(*) FROM sourcebox_smart_albums", &counts.SmartAlbums},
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
	actions, err := s.effectiveSourceboxActionSummaries()
	if err != nil {
		return nil, err
	}
	out := make([]SourceboxActionSummary, 0)
	for _, action := range actions {
		if actionType == "" || action.Type == actionType {
			out = append(out, action)
			if limit > 0 && len(out) == limit {
				break
			}
		}
	}
	return out, nil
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

func (s *Store) ListSourceboxPhotos(limit int) ([]SourceboxPhotoSummary, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT id,album_id,file_name,relative_path,status,COALESCE(taken_at,'')
FROM sourcebox_photos ORDER BY COALESCE(taken_at,create_time,'') DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SourceboxPhotoSummary, 0)
	for rows.Next() {
		var photo SourceboxPhotoSummary
		if err := rows.Scan(&photo.ID, &photo.AlbumID, &photo.FileName, &photo.RelativePath,
			&photo.Status, &photo.TakenAt); err != nil {
			return nil, err
		}
		out = append(out, photo)
	}
	return out, rows.Err()
}
