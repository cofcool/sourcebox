package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

const ClipboardHistoryLimit = 50

type ClipboardEntry struct {
	ID       string `json:"id"`
	Content  string `json:"content"`
	CopiedAt string `json:"copiedAt"`
}

func ClipboardEntryID(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func (s *Store) SaveClipboardContent(content string) (ClipboardEntry, error) {
	if strings.TrimSpace(content) == "" {
		return ClipboardEntry{}, errors.New("clipboard content is empty")
	}
	entry := ClipboardEntry{
		ID:       ClipboardEntryID(content),
		Content:  content,
		CopiedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	if _, err := s.db.Exec(`INSERT INTO clipboard_entries(id,content,copied_at) VALUES(?,?,?)
ON CONFLICT(id) DO UPDATE SET content=excluded.content,copied_at=excluded.copied_at`,
		entry.ID, entry.Content, entry.CopiedAt); err != nil {
		return ClipboardEntry{}, fmt.Errorf("save clipboard entry: %w", err)
	}
	if _, err := s.db.Exec(`DELETE FROM clipboard_entries
WHERE id NOT IN (SELECT id FROM clipboard_entries ORDER BY copied_at DESC,id DESC LIMIT ?)`,
		ClipboardHistoryLimit); err != nil {
		return ClipboardEntry{}, fmt.Errorf("trim clipboard history: %w", err)
	}
	return entry, nil
}

func (s *Store) ListClipboardEntries() ([]ClipboardEntry, error) {
	rows, err := s.db.Query(`SELECT id,content,copied_at FROM clipboard_entries
ORDER BY copied_at DESC,id DESC LIMIT ?`, ClipboardHistoryLimit)
	if err != nil {
		return nil, fmt.Errorf("list clipboard entries: %w", err)
	}
	defer rows.Close()
	entries := make([]ClipboardEntry, 0)
	for rows.Next() {
		var entry ClipboardEntry
		if err := rows.Scan(&entry.ID, &entry.Content, &entry.CopiedAt); err != nil {
			return nil, fmt.Errorf("read clipboard entry: %w", err)
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) UpdateClipboardEntry(id, content string) (ClipboardEntry, error) {
	if strings.TrimSpace(content) == "" {
		return ClipboardEntry{}, errors.New("clipboard content is empty")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return ClipboardEntry{}, fmt.Errorf("begin clipboard update: %w", err)
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM clipboard_entries WHERE id=?`, id).Scan(&exists); err != nil {
		return ClipboardEntry{}, fmt.Errorf("find clipboard entry: %w", err)
	}
	if exists == 0 {
		return ClipboardEntry{}, errors.New("clipboard entry not found")
	}

	entry := ClipboardEntry{
		ID:       ClipboardEntryID(content),
		Content:  content,
		CopiedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	if entry.ID == id {
		if _, err := tx.Exec(`UPDATE clipboard_entries SET content=?,copied_at=? WHERE id=?`,
			entry.Content, entry.CopiedAt, id); err != nil {
			return ClipboardEntry{}, fmt.Errorf("update clipboard entry: %w", err)
		}
	} else {
		if _, err := tx.Exec(`DELETE FROM clipboard_entries WHERE id=?`, id); err != nil {
			return ClipboardEntry{}, fmt.Errorf("replace clipboard entry: %w", err)
		}
		if _, err := tx.Exec(`INSERT INTO clipboard_entries(id,content,copied_at) VALUES(?,?,?)
ON CONFLICT(id) DO UPDATE SET content=excluded.content,copied_at=excluded.copied_at`,
			entry.ID, entry.Content, entry.CopiedAt); err != nil {
			return ClipboardEntry{}, fmt.Errorf("save edited clipboard entry: %w", err)
		}
	}
	if _, err := tx.Exec(`DELETE FROM clipboard_entries
WHERE id NOT IN (SELECT id FROM clipboard_entries ORDER BY copied_at DESC,id DESC LIMIT ?)`,
		ClipboardHistoryLimit); err != nil {
		return ClipboardEntry{}, fmt.Errorf("trim clipboard history: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return ClipboardEntry{}, fmt.Errorf("commit clipboard update: %w", err)
	}
	return entry, nil
}

func (s *Store) DeleteClipboardEntry(id string) error {
	result, err := s.db.Exec(`DELETE FROM clipboard_entries WHERE id=?`, id)
	if err != nil {
		return fmt.Errorf("delete clipboard entry: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted clipboard entry: %w", err)
	}
	if deleted == 0 {
		return errors.New("clipboard entry not found")
	}
	return nil
}

func (s *Store) ClearClipboardHistory() error {
	if _, err := s.db.Exec(`DELETE FROM clipboard_entries`); err != nil {
		return fmt.Errorf("clear clipboard history: %w", err)
	}
	return nil
}
