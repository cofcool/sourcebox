package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func (s *Services) SyncSourceboxData() (store.SourceboxCounts, error) {
	return s.syncSourceboxData(false)
}

func (s *Services) FullSyncSourceboxData() (store.SourceboxCounts, error) {
	return s.syncSourceboxData(true)
}

func (s *Services) syncSourceboxData(forceFull bool) (store.SourceboxCounts, error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	pending, err := s.store.SourceboxPendingChanges()
	if err != nil {
		return store.SourceboxCounts{}, fmt.Errorf("read pending Sourcebox changes: %w", err)
	}
	for _, change := range pending {
		if err := s.pushSourceboxChange(change); err != nil {
			return store.SourceboxCounts{}, fmt.Errorf(
				"push Sourcebox change %d (%s/%s): %w",
				change.ID, change.Entity, change.Operation, err,
			)
		}
		if err := s.store.CompleteSourceboxChange(change); err != nil {
			return store.SourceboxCounts{}, fmt.Errorf("complete Sourcebox change %d: %w", change.ID, err)
		}
	}

	cursors := map[string]string{}
	if !forceFull {
		cursors, err = s.store.SourceboxSyncCursors()
		if err != nil {
			return store.SourceboxCounts{}, fmt.Errorf("read Sourcebox sync cursors: %w", err)
		}
	}
	var snapshot store.SourceboxSnapshot
	if err := s.getBackendJSON(exportPath("/action/exportAll", cursors["actions"]), &snapshot.Actions); err != nil {
		return store.SourceboxCounts{}, err
	}
	if err := s.getBackendJSON(exportPath("/cmd/exportAll", cursors["commands"]), &snapshot.Commands); err != nil {
		return store.SourceboxCounts{}, err
	}

	var actionTypes struct {
		Types  []store.SourceboxActionType `json:"types"`
		States string                      `json:"states"`
	}
	if err := s.getBackendJSON("/action/types", &actionTypes); err != nil {
		return store.SourceboxCounts{}, err
	}
	snapshot.ActionTypes = actionTypes.Types
	snapshot.ActionTypeState = actionTypes.States

	var recommendationResponse json.RawMessage
	if err := s.getBackendJSON(
		exportPath("/action/recommend", cursors["recommendations"]),
		&recommendationResponse,
	); err != nil {
		return store.SourceboxCounts{}, err
	}
	recommendations, err := decodeRecommendations(recommendationResponse)
	if err != nil {
		return store.SourceboxCounts{}, fmt.Errorf("decode /action/recommend response: %w", err)
	}
	snapshot.Recommendations = recommendations
	nextCursors := map[string]string{
		"actions":  maxSyncCursor(cursors["actions"], actionUpdateTimes(snapshot.Actions)...),
		"commands": maxSyncCursor(cursors["commands"], commandUpdateTimes(snapshot.Commands)...),
		"recommendations": maxSyncCursor(
			cursors["recommendations"], recommendationUpdateTimes(snapshot.Recommendations)...,
		),
		"types": maxSyncCursor(cursors["types"], actionTypeCreateTimes(snapshot.ActionTypes)...),
	}
	fullDatasets := map[string]bool{
		"actions":         forceFull || cursors["actions"] == "",
		"commands":        forceFull || cursors["commands"] == "",
		"recommendations": forceFull || cursors["recommendations"] == "",
	}
	if err := s.store.ApplySourceboxSnapshot(snapshot, nextCursors, fullDatasets, forceFull); err != nil {
		return store.SourceboxCounts{}, fmt.Errorf("save synchronized data: %w", err)
	}
	return s.store.SourceboxCounts()
}

func (s *Services) pushSourceboxChange(change store.SourceboxPendingChange) error {
	var method, path, body string
	switch change.Entity + "/" + change.Operation {
	case "action/save":
		if change.Action == nil {
			return fmt.Errorf("pending action save %d is missing action fields", change.ID)
		}
		encoded, err := json.Marshal(change.Action)
		if err != nil {
			return fmt.Errorf("encode action: %w", err)
		}
		method, path, body = "POST", "/action", string(encoded)
	case "action/delete":
		method, path = "DELETE", "/action/"+url.PathEscape(change.EntityID)
	case "action-comment/save":
		if change.Comment == nil {
			return fmt.Errorf("pending action comment save %d is missing comment fields", change.ID)
		}
		encoded, err := json.Marshal(change.Comment)
		if err != nil {
			return fmt.Errorf("encode action comment: %w", err)
		}
		method, path, body = "POST",
			"/action/comment/"+url.PathEscape(change.EntityID), string(encoded)
	case "action-checklist/save":
		if change.Checklist == nil {
			return fmt.Errorf("pending checklist save %d is missing checklist fields", change.ID)
		}
		encoded, err := json.Marshal(change.Checklist)
		if err != nil {
			return fmt.Errorf("encode action checklist: %w", err)
		}
		method, path, body = "POST",
			"/action/checklist/"+url.PathEscape(change.EntityID), string(encoded)
	case "action-checklist/delete":
		method, path = "DELETE", "/action/checklist/"+url.PathEscape(change.EntityID)
	default:
		return fmt.Errorf("unsupported pending operation %s/%s", change.Entity, change.Operation)
	}
	response, err := s.requestBackend(method, path, body, 32<<20)
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return backendResponseError(path, response.StatusCode, response.Body)
	}
	return nil
}

func exportPath(path, updateTime string) string {
	if updateTime == "" {
		return path
	}
	query := url.Values{}
	query.Set("updateTime", updateTime)
	return path + "?" + query.Encode()
}

func maxSyncCursor(previous string, updates ...*string) string {
	latest := previous
	for _, update := range updates {
		if update != nil && *update > latest {
			latest = *update
		}
	}
	return latest
}

func actionUpdateTimes(actions []store.SourceboxExport) []*string {
	var updates []*string
	for _, action := range actions {
		updates = append(updates, action.Record.UpdateTime)
		for _, comment := range action.Comments {
			updates = append(updates, comment.UpdateTime)
		}
		for _, checklist := range action.Checklists {
			updates = append(updates, checklist.UpdateTime)
		}
		if action.Habit != nil {
			updates = append(updates, action.Habit.UpdateTime)
		}
	}
	return updates
}

func commandUpdateTimes(commands []store.SourceboxCommand) []*string {
	updates := make([]*string, 0, len(commands))
	for _, command := range commands {
		updates = append(updates, command.UpdateTime)
	}
	return updates
}

func recommendationUpdateTimes(recommendations []store.SourceboxRecommendation) []*string {
	updates := make([]*string, 0, len(recommendations))
	for _, recommendation := range recommendations {
		updates = append(updates, recommendation.UpdateTime)
	}
	return updates
}

func actionTypeCreateTimes(actionTypes []store.SourceboxActionType) []*string {
	updates := make([]*string, 0, len(actionTypes))
	for _, actionType := range actionTypes {
		updates = append(updates, actionType.CreateTime)
	}
	return updates
}

func decodeRecommendations(data []byte) ([]store.SourceboxRecommendation, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		return nil, fmt.Errorf("expected a recommendation array or object, got %s", trimmed)
	}
	switch trimmed[0] {
	case '[':
		var entries []json.RawMessage
		if err := json.Unmarshal(data, &entries); err != nil {
			return nil, err
		}
		recommendations := make([]store.SourceboxRecommendation, 0, len(entries))
		for i, entry := range entries {
			recommendation, err := decodeRecommendation(entry)
			if err != nil {
				return nil, fmt.Errorf("recommendation %d: %w", i, err)
			}
			recommendations = append(recommendations, recommendation)
		}
		return recommendations, nil
	case '{':
		var object map[string]json.RawMessage
		if err := json.Unmarshal(data, &object); err != nil {
			return nil, err
		}
		for _, key := range []string{"recommendations", "recommendation", "recommend", "data", "items", "records", "results", "result", "list"} {
			if value, ok := object[key]; ok {
				recommendations, err := decodeRecommendations(value)
				if err == nil {
					return recommendations, nil
				}
			}
		}
		recommendation, err := decodeRecommendation(data)
		if err != nil {
			return nil, fmt.Errorf("unsupported recommendation object: %w", err)
		}
		return []store.SourceboxRecommendation{recommendation}, nil
	default:
		return nil, fmt.Errorf("expected a recommendation array or object, got %s", trimmed[:1])
	}
}

func decodeRecommendation(data []byte) (store.SourceboxRecommendation, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return store.SourceboxRecommendation{}, err
	}
	readString := func(keys ...string) string {
		for _, key := range keys {
			var value string
			if raw, ok := fields[key]; ok && json.Unmarshal(raw, &value) == nil {
				return value
			}
		}
		return ""
	}
	recommendation := store.SourceboxRecommendation{
		ID:     readString("id"),
		DataID: readString("dataId", "data_id"),
		Table:  readString("table", "tableName", "table_name"),
	}
	if recommendation.ID == "" || recommendation.DataID == "" || recommendation.Table == "" {
		return store.SourceboxRecommendation{}, fmt.Errorf("missing required id, dataId, or table field")
	}
	if raw, ok := fields["createTime"]; ok {
		if err := json.Unmarshal(raw, &recommendation.CreateTime); err != nil {
			return store.SourceboxRecommendation{}, fmt.Errorf("invalid createTime: %w", err)
		}
	} else if raw, ok := fields["create_time"]; ok {
		if err := json.Unmarshal(raw, &recommendation.CreateTime); err != nil {
			return store.SourceboxRecommendation{}, fmt.Errorf("invalid create_time: %w", err)
		}
	}
	if raw, ok := fields["updateTime"]; ok {
		if err := json.Unmarshal(raw, &recommendation.UpdateTime); err != nil {
			return store.SourceboxRecommendation{}, fmt.Errorf("invalid updateTime: %w", err)
		}
	} else if raw, ok := fields["update_time"]; ok {
		if err := json.Unmarshal(raw, &recommendation.UpdateTime); err != nil {
			return store.SourceboxRecommendation{}, fmt.Errorf("invalid update_time: %w", err)
		}
	}
	if raw, ok := fields["deleted"]; ok {
		if err := json.Unmarshal(raw, &recommendation.Deleted); err != nil {
			return store.SourceboxRecommendation{}, fmt.Errorf("invalid deleted: %w", err)
		}
	}
	return recommendation, nil
}

func (s *Services) SourceboxCounts() (store.SourceboxCounts, error) {
	return s.store.SourceboxCounts()
}

func (s *Services) ListSourceboxActions(actionType string, limit int) ([]store.SourceboxActionSummary, error) {
	return s.store.ListSourceboxActions(actionType, limit)
}

func (s *Services) SearchSourceboxActions(
	filters store.SourceboxActionSearchFilters, limit, offset int,
) ([]store.SourceboxActionSummary, int, error) {
	return s.store.SearchSourceboxActions(filters, limit, offset)
}

func (s *Services) ListSourceboxActionSearchOptions(actionType, field string) ([]string, error) {
	return s.store.ListSourceboxActionSearchOptions(actionType, field)
}

func (s *Services) ListRecommendedSourceboxActionIDs() ([]string, error) {
	return s.store.ListRecommendedSourceboxActionIDs()
}

func (s *Services) RecommendSourceboxAction(actionID string) error {
	actionID = strings.TrimSpace(actionID)
	if actionID == "" {
		return errors.New("action ID is required")
	}
	path := "/action/recommend/" + url.PathEscape(actionID)
	response, err := s.requestBackend("POST", path, "", 2<<20)
	if err != nil {
		return fmt.Errorf("recommend action %s: %w", actionID, err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return backendResponseError(path, response.StatusCode, response.Body)
	}
	var recommendation store.SourceboxRecommendation
	if err := json.Unmarshal([]byte(response.Body), &recommendation); err != nil {
		return fmt.Errorf("decode recommendation for action %s: %w", actionID, err)
	}
	if recommendation.DataID != actionID || recommendation.Table != "action_record" || recommendation.Deleted {
		return fmt.Errorf("backend returned an invalid recommendation for action %s", actionID)
	}
	if err := s.store.SaveSourceboxRecommendation(recommendation); err != nil {
		return fmt.Errorf("cache recommendation for action %s: %w", actionID, err)
	}
	return nil
}

func (s *Services) ListSourceboxNotes(limit int) ([]store.SourceboxNote, error) {
	return s.store.ListSourceboxNotes(limit)
}

func (s *Services) ListSourceboxCommands() ([]store.SourceboxCommand, error) {
	return s.store.ListSourceboxCommands()
}

func (s *Services) SearchSourceboxCommands(query string, recommendedOnly bool) ([]store.SourceboxCommand, error) {
	return s.store.SearchSourceboxCommands(query, recommendedOnly)
}

func (s *Services) SetSourceboxCommandRecommended(commandID string, recommended bool) error {
	return s.store.SetSourceboxCommandRecommended(commandID, recommended)
}

func (s *Services) ListRecommendedSourceboxCommandIDs() ([]string, error) {
	return s.store.ListRecommendedSourceboxCommandIDs()
}

func (s *Services) SaveSourceboxCommand(command store.SourceboxCommand) (store.SourceboxCommand, error) {
	if strings.TrimSpace(command.Cmd) == "" {
		return store.SourceboxCommand{}, errors.New("command text is required")
	}
	body, err := json.Marshal(command)
	if err != nil {
		return store.SourceboxCommand{}, fmt.Errorf("encode Sourcebox command: %w", err)
	}
	response, err := s.requestBackend("POST", "/cmd", string(body), 2<<20)
	if err != nil {
		return store.SourceboxCommand{}, fmt.Errorf("save Sourcebox command: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return store.SourceboxCommand{}, backendResponseError("/cmd", response.StatusCode, response.Body)
	}
	var saved store.SourceboxCommand
	if err := json.Unmarshal([]byte(response.Body), &saved); err != nil {
		return store.SourceboxCommand{}, fmt.Errorf("decode saved Sourcebox command: %w", err)
	}
	if saved.ID == nil || strings.TrimSpace(*saved.ID) == "" {
		return store.SourceboxCommand{}, errors.New("saved Sourcebox command response is missing its ID")
	}
	if err := s.store.SaveSourceboxCommand(saved); err != nil {
		return store.SourceboxCommand{}, fmt.Errorf("cache saved Sourcebox command: %w", err)
	}
	return saved, nil
}

func (s *Services) getBackendJSON(path string, target any) error {
	response, err := s.requestBackend("GET", path, "", 32<<20)
	if err != nil {
		return fmt.Errorf("request %s: %w", path, err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return backendResponseError(path, response.StatusCode, response.Body)
	}
	if err := json.Unmarshal([]byte(response.Body), target); err != nil {
		return fmt.Errorf("decode %s response: %w", path, err)
	}
	return nil
}

func backendResponseError(path string, statusCode int, responseBody string) error {
	body := strings.TrimSpace(responseBody)
	if len(body) > 300 {
		body = body[:300] + "..."
	}
	return fmt.Errorf("request %s returned HTTP %d: %s", path, statusCode, body)
}
