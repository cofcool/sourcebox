package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func (s *Services) CreateTodo(name, remark string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("todo title is required")
	}
	remark = strings.TrimSpace(remark)
	now := time.Now().Format("2006-01-02 15:04:05")
	action := store.SourceboxAction{
		ID: newID(), Name: name, Type: "todo", State: "todo",
		Remark: stringPointer(remark), Start: stringPointer(now), End: stringPointer(now),
		CreateTime: stringPointer(now), UpdateTime: stringPointer(now),
	}
	if err := s.store.EnqueueSourceboxActionSave(action); err != nil {
		return fmt.Errorf("save todo: %w", err)
	}
	return nil
}

func (s *Services) GetTodo(id string) (store.SourceboxAction, error) {
	action, err := s.store.GetSourceboxAction(id)
	if err != nil {
		return store.SourceboxAction{}, fmt.Errorf("load todo: %w", err)
	}
	if action.Type != "todo" {
		return store.SourceboxAction{}, errors.New("action is not a todo")
	}
	return action, nil
}

func (s *Services) UpdateTodo(id, name, remark, state, start string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("todo title is required")
	}
	if state != "todo" && state != "doing" && state != "done" && state != "cancel" {
		return errors.New("unsupported todo state")
	}
	start, err := normalizeTodoStart(start)
	if err != nil {
		return err
	}
	action, err := s.GetTodo(id)
	if err != nil {
		return err
	}
	previousState := action.State
	now := time.Now().Format("2006-01-02 15:04:05")
	action.Name = name
	action.Remark = stringPointer(strings.TrimSpace(remark))
	action.State = state
	action.Start = stringPointer(start)
	action.UpdateTime = stringPointer(now)
	if state == "done" || state == "cancel" {
		if action.End == nil || previousState != state {
			action.End = stringPointer(now)
		}
	} else {
		action.End = nil
	}
	if err := s.store.EnqueueSourceboxActionSave(action); err != nil {
		return fmt.Errorf("update todo: %w", err)
	}
	return nil
}

func (s *Services) SetTodoState(id, state string) error {
	if state != "todo" && state != "done" {
		return errors.New("todo state must be todo or done")
	}
	action, err := s.GetTodo(id)
	if err != nil {
		return err
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	action.State = state
	action.UpdateTime = stringPointer(now)
	if state == "done" {
		action.End = stringPointer(now)
	} else {
		action.End = nil
	}
	if err := s.store.EnqueueSourceboxActionSave(action); err != nil {
		return fmt.Errorf("update todo: %w", err)
	}
	return nil
}

func normalizeTodoStart(value string) (string, error) {
	value = strings.TrimSpace(value)
	layouts := []string{
		"2006-01-02 15:04:05",
		time.RFC3339,
		"2006-01-02",
	}
	for _, layout := range layouts {
		parsed, err := time.ParseInLocation(layout, value, time.Local)
		if err == nil {
			return parsed.Local().Format("2006-01-02 15:04:05"), nil
		}
	}
	return "", errors.New("start time must use YYYY-MM-DD HH:MM:SS")
}
