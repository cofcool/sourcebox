package app

import (
	"os"
	"path/filepath"
)

func DataDir() (string, error) {
	dir, err := AppFile("desktop")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func AppFile(sub string) (string, error) {
	base, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, ".mytool", sub)
	return dir, nil
}
