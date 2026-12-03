package service

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func (s *Services) ListRecords() ([]store.SourceboxActionSummary, error) {
	return s.store.ListSourceboxActions("record", 0)
}

func (s *Services) GetRecord(id string) (store.SourceboxAction, error) {
	action, err := s.store.GetSourceboxAction(id)
	if err != nil {
		return store.SourceboxAction{}, fmt.Errorf("load record: %w", err)
	}
	if action.Type != "record" {
		return store.SourceboxAction{}, errors.New("action is not a record")
	}
	return action, nil
}

func (s *Services) SaveRecord(action store.SourceboxAction, durationHours string) error {
	action.Name = strings.TrimSpace(action.Name)
	if action.Name == "" {
		return errors.New("record title is required")
	}
	if action.State == "" {
		action.State = "todo"
	}
	if action.State != "todo" && action.State != "doing" && action.State != "done" && action.State != "cancel" {
		return errors.New("unsupported record state")
	}

	now := time.Now().Format("2006-01-02 15:04:05")
	if action.ID == "" {
		action.ID = newID()
		action.CreateTime = stringPointer(now)
		if strings.TrimSpace(stringValue(action.Start)) == "" {
			action.Start = stringPointer(now)
		}
	} else {
		existing, err := s.GetRecord(action.ID)
		if err != nil {
			return err
		}
		action.CreateTime = existing.CreateTime
		action.Icon = existing.Icon
		action.Index = existing.Index
		action.Device = existing.Device
		action.Rating = existing.Rating
		action.Comments = existing.Comments
	}
	start, err := normalizeRecordTime(stringValue(action.Start))
	if err != nil {
		return fmt.Errorf("record start time: %w", err)
	}
	end, err := normalizeRecordTime(stringValue(action.End))
	if err != nil {
		return fmt.Errorf("record end time: %w", err)
	}
	action.Start = optionalStringPointer(start)
	action.End = optionalStringPointer(end)
	action.Category = optionalStringPointer(strings.TrimSpace(stringValue(action.Category)))
	action.Remark = optionalStringPointer(strings.TrimSpace(stringValue(action.Remark)))
	action.Labels = optionalStringPointer(normalizeLabels(stringValue(action.Labels)))
	duration, err := durationSeconds(durationHours)
	if err != nil {
		return err
	}
	action.Duration = duration
	action.Type = "record"
	action.UpdateTime = stringPointer(now)
	if err := s.store.EnqueueSourceboxActionSave(action); err != nil {
		return fmt.Errorf("save record: %w", err)
	}
	return nil
}

func (s *Services) RecordComments(id string) ([]store.SourceboxActionComment, error) {
	if _, err := s.GetRecord(id); err != nil {
		return nil, err
	}
	return s.store.ListSourceboxActionComments(id)
}

func (s *Services) RecordChecklists(id string) ([]store.SourceboxChecklist, error) {
	if _, err := s.GetRecord(id); err != nil {
		return nil, err
	}
	return s.store.ListSourceboxChecklists(id)
}

func (s *Services) AddRecordComment(actionID, content string) error {
	if _, err := s.GetRecord(actionID); err != nil {
		return err
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return errors.New("comment content is required")
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	comment := store.SourceboxActionComment{
		ID: newID(), ActionID: actionID, Content: content,
		CreateTime: stringPointer(now), UpdateTime: stringPointer(now),
	}
	if err := s.store.EnqueueSourceboxActionCommentSave(comment); err != nil {
		return fmt.Errorf("save record comment: %w", err)
	}
	return nil
}

func (s *Services) SaveRecordChecklist(checklist store.SourceboxChecklist) error {
	if _, err := s.GetRecord(checklist.ActionID); err != nil {
		return err
	}
	checklist.Content = strings.TrimSpace(checklist.Content)
	if checklist.Content == "" {
		return errors.New("checklist content is required")
	}
	if checklist.ID == "" {
		checklist.ID = newID()
	}
	if checklist.First > checklist.Current || checklist.Current > checklist.Last {
		return errors.New("checklist current value must be within its range")
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	if checklist.CreateTime == nil {
		checklist.CreateTime = stringPointer(now)
	}
	checklist.UpdateTime = stringPointer(now)
	if err := s.store.EnqueueSourceboxChecklistSave(checklist); err != nil {
		return fmt.Errorf("save record checklist: %w", err)
	}
	return nil
}

func (s *Services) DeleteRecordChecklist(id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("checklist ID is required")
	}
	if err := s.store.EnqueueSourceboxChecklistDelete(id); err != nil {
		return fmt.Errorf("delete record checklist: %w", err)
	}
	return nil
}

func normalizeRecordTime(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	layouts := []string{
		"2006-01-02 15:04:05",
		time.RFC3339,
		"2006-01-02",
	}
	for _, layout := range layouts {
		parsed, err := time.ParseInLocation(layout, value, time.Local)
		if err == nil {
			if layout == "2006-01-02" {
				return parsed.Format("2006-01-02"), nil
			}
			return parsed.Local().Format("2006-01-02 15:04:05"), nil
		}
	}
	return "", errors.New("must use YYYY-MM-DD HH:MM:SS")
}

func normalizeLabels(value string) string {
	seen := make(map[string]struct{})
	labels := make([]string, 0)
	for _, label := range strings.Split(value, ",") {
		label = strings.TrimSpace(label)
		if label == "" {
			continue
		}
		if _, ok := seen[label]; ok {
			continue
		}
		seen[label] = struct{}{}
		labels = append(labels, label)
	}
	return strings.Join(labels, ",")
}

func durationSeconds(value string) (*int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	hours, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(hours) || math.IsInf(hours, 0) || hours < 0 ||
		hours > float64(math.MaxInt)/3600 {
		return nil, errors.New("duration must be a non-negative number of hours")
	}
	seconds := int(math.Round(hours * 3600))
	return &seconds, nil
}

func optionalStringPointer(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
