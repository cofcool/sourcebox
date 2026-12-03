package app

import (
	"fmt"
	"runtime/debug"
	"time"
)

var (
	BuildDate string
	CommitID  string
)

func About() string {
	buildDate, commitID := BuildDate, CommitID
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.time":
				if buildDate == "" {
					buildDate = setting.Value
				}
			case "vcs.revision":
				if commitID == "" {
					commitID = setting.Value
				}
			}
		}
	}
	if parsed, err := time.Parse(time.RFC3339, buildDate); err == nil {
		buildDate = parsed.Local().Format("2006010215")
	}
	if buildDate == "" {
		buildDate = "unknown"
	}
	if commitID == "" {
		commitID = "unknown"
	} else if len(commitID) > 7 {
		commitID = commitID[:7]
	}
	return fmt.Sprintf("CofCool@TheSourceBox %s(%s)", buildDate, commitID)
}
