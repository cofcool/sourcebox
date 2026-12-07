package service

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func (s *Services) TimerSettings() (int, int, error) {
	workMinutes, breakMinutes := 40, 5
	if value, err := s.store.GetConfig("timer.work_minutes"); err == nil {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 240 {
			return 0, 0, fmt.Errorf("invalid saved work duration %q", value)
		}
		workMinutes = parsed
	} else if !errors.Is(err, sql.ErrNoRows) {
		return 0, 0, err
	}
	if value, err := s.store.GetConfig("timer.break_minutes"); err == nil {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 240 {
			return 0, 0, fmt.Errorf("invalid saved break duration %q", value)
		}
		breakMinutes = parsed
	} else if !errors.Is(err, sql.ErrNoRows) {
		return 0, 0, err
	}
	return workMinutes, breakMinutes, nil
}

func (s *Services) TimerDailyStatistics(actionID string) ([]store.SourceboxTimerDailyStatistic, error) {
	statistics, err := s.store.ListSourceboxTimerDailyStatistics(actionID)
	if err != nil {
		return nil, fmt.Errorf("load timer daily statistics: %w", err)
	}
	return statistics, nil
}

func (s *Services) SaveTimerRule(id, name string, workMinutes, breakMinutes int) (store.SourceboxAction, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return store.SourceboxAction{}, errors.New("timer rule name is required")
	}
	if workMinutes < 1 || workMinutes > 240 || breakMinutes < 1 || breakMinutes > 240 {
		return store.SourceboxAction{}, errors.New("work and break durations must be between 1 and 240 minutes")
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	if id == "" {
		id = newID()
	}
	action := store.SourceboxAction{
		ID: id, Name: name, Type: "timer", State: "doing",
		Labels: stringPointer(""), Remark: stringPointer(fmt.Sprintf("work:%d;break:%d", workMinutes, breakMinutes)),
		Start: &now, CreateTime: &now, UpdateTime: &now,
	}
	if s.BackendURL() == "" {
		if err := s.store.SaveSourceboxAction(action); err != nil {
			return store.SourceboxAction{}, fmt.Errorf("save local timer rule: %w", err)
		}
		if err := s.store.SetConfig("timer.work_minutes", fmt.Sprint(workMinutes)); err != nil {
			return store.SourceboxAction{}, err
		}
		if err := s.store.SetConfig("timer.break_minutes", fmt.Sprint(breakMinutes)); err != nil {
			return store.SourceboxAction{}, err
		}
		return action, nil
	}
	body, err := json.Marshal(action)
	if err != nil {
		return store.SourceboxAction{}, err
	}
	response, err := s.RequestBackend("POST", "/action", string(body))
	if err != nil {
		return store.SourceboxAction{}, fmt.Errorf("save timer rule: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return store.SourceboxAction{}, fmt.Errorf("save timer rule returned HTTP %d: %s", response.StatusCode, response.Body)
	}
	var saved store.SourceboxAction
	if err := json.Unmarshal([]byte(response.Body), &saved); err != nil {
		return store.SourceboxAction{}, fmt.Errorf("decode saved timer rule: %w", err)
	}
	if saved.ID == "" {
		return store.SourceboxAction{}, errors.New("save timer rule response did not include an id")
	}
	if err := s.store.SaveSourceboxAction(saved); err != nil {
		return store.SourceboxAction{}, fmt.Errorf("cache timer rule: %w", err)
	}
	if err := s.store.SetConfig("timer.work_minutes", fmt.Sprint(workMinutes)); err != nil {
		return store.SourceboxAction{}, err
	}
	if err := s.store.SetConfig("timer.break_minutes", fmt.Sprint(breakMinutes)); err != nil {
		return store.SourceboxAction{}, err
	}
	return saved, nil
}

func (s *Services) SaveTimerPhase(actionID, phase string, elapsed time.Duration, ruleMinutes int) error {
	if phase != "work" && phase != "break" {
		return errors.New("timer phase must be work or break")
	}
	if strings.TrimSpace(actionID) == "" {
		return errors.New("timer rule must be saved before recording a phase")
	}
	if ruleMinutes < 1 || ruleMinutes > 240 {
		return errors.New("timer rule duration must be between 1 and 240 minutes")
	}
	elapsedSeconds := int(elapsed / time.Second)
	if elapsedSeconds <= 0 {
		return nil
	}
	checklist := store.SourceboxChecklist{
		ID: newID(), ActionID: actionID, Content: phase, First: 0, Last: ruleMinutes,
		Current: min(elapsedSeconds/60, ruleMinutes),
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	checklist.CreateTime, checklist.UpdateTime = &now, &now
	if s.BackendURL() == "" {
		if err := s.store.SaveSourceboxChecklist(checklist); err != nil {
			return fmt.Errorf("save local %s phase: %w", phase, err)
		}
		return nil
	}
	body, err := json.Marshal(checklist)
	if err != nil {
		return err
	}
	path := "/action/checklist/" + url.PathEscape(actionID)
	response, err := s.RequestBackend("POST", path, string(body))
	if err != nil {
		return fmt.Errorf("save %s phase: %w", phase, err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("save %s phase returned HTTP %d: %s", phase, response.StatusCode, response.Body)
	}
	if response.Body != "" {
		var saved store.SourceboxChecklist
		if err := json.Unmarshal([]byte(response.Body), &saved); err != nil {
			return fmt.Errorf("decode saved %s phase: %w", phase, err)
		}
		if saved.ID != "" {
			checklist = saved
		}
	}
	if err := s.store.SaveSourceboxChecklist(checklist); err != nil {
		return fmt.Errorf("cache %s phase: %w", phase, err)
	}
	return nil
}

func stringPointer(value string) *string { return &value }
