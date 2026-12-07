package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func TestSyncSourceboxDataUsesSessionCredentialsAndPersistsExports(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, password, ok := r.BasicAuth()
		if !ok || username != "tester" || password != "secret" {
			http.Error(w, "missing Basic auth", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/action/exportAll":
			fmt.Fprint(w, `[{"record":{"id":"a1","name":"Read","type":"book","state":"done","comments":["nice"]},"comments":[],"checklists":[]}]`)
		case "/note/exportAll":
			fmt.Fprint(w, `[{"id":"n1","content":"memo","date":"2026-11-24 10:00:00","state":"NORMAL"}]`)
		case "/cmd/exportAll":
			fmt.Fprint(w, `[{"id":"c1","cmd":"git status","tags":"git, ops","frequency":2}]`)
		case "/action/types":
			fmt.Fprint(w, `{"types":[{"id":"book","name":"Book","type":"record"}],"states":"todo,done"}`)
		case "/action/recommend":
			fmt.Fprint(w, `{"data":[{"id":"r1","dataId":"a1","table":"action"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	services := New(db)
	if err := services.SetBackendCredentials(server.URL, "tester", "secret"); err != nil {
		t.Fatal(err)
	}
	counts, err := services.SyncSourceboxData()
	if err != nil {
		t.Fatal(err)
	}
	if counts.Actions != 1 || counts.Books != 1 || counts.Notes != 0 ||
		counts.Commands != 1 || counts.ActionTypes != 1 || counts.Recommendations != 1 {
		t.Fatalf("unexpected sync counts: %+v", counts)
	}
	actions, err := services.ListSourceboxActions("book", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Name != "Read" || actions[0].State != "done" {
		t.Fatalf("unexpected synced actions: %+v", actions)
	}
	commands, err := services.ListSourceboxCommands()
	if err != nil {
		t.Fatal(err)
	}
	if len(commands) != 1 || commands[0].Cmd != "git status" ||
		!reflect.DeepEqual(commands[0].Tags, []string{"git", "ops"}) {
		t.Fatalf("unexpected synced commands: %+v", commands)
	}
	if _, err := db.GetConfig("api.password"); err == nil {
		t.Fatal("backend password must not be persisted")
	}
}

func TestSyncBackfillsAndDisplaysHabitDefinitions(t *testing.T) {
	actionExportCursor := "2026-12-06 09:00:00"
	actionExportRequestedWithoutCursor := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/action/exportAll":
			actionExportRequestedWithoutCursor = r.URL.Query().Get("updateTime") == ""
			fmt.Fprint(w, `[{"record":{"id":"h1","name":"Reading","type":"habit","state":"doing"},"comments":[],"checklists":[]}]`)
		case "/action/habit/h1":
			fmt.Fprint(w, `{"action":{"id":"h1","name":"Reading","type":"habit","state":"doing"},"habit":{"id":"h1","actionId":"h1","category":"check","freqNum":1,"freqDen":7},"checkLists":[{"id":"h1:2026-12-07","actionId":"h1","content":"1-7","current":1,"createTime":"2026-12-07 08:00:00"}]}`)
		case "/cmd/exportAll":
			fmt.Fprint(w, `[]`)
		case "/action/types":
			fmt.Fprint(w, `{"types":[],"states":""}`)
		case "/action/recommend":
			fmt.Fprint(w, `[]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.ApplySourceboxSnapshot(store.SourceboxSnapshot{
		Actions: []store.SourceboxExport{{
			Record: store.SourceboxAction{ID: "h1", Name: "Reading", Type: "habit", State: "doing"},
		}},
	}, map[string]string{"actions": actionExportCursor}, map[string]bool{"actions": true}, false); err != nil {
		t.Fatal(err)
	}

	services := New(db)
	if err := services.SetBackendCredentials(server.URL, "", ""); err != nil {
		t.Fatal(err)
	}
	counts, err := services.SyncSourceboxData()
	if err != nil {
		t.Fatal(err)
	}
	if !actionExportRequestedWithoutCursor {
		t.Fatal("expected a full actions export to backfill previously missed habit definitions")
	}
	if counts.Habits != 1 {
		t.Fatalf("habit count after sync = %d, want 1", counts.Habits)
	}
	habits, err := services.ListSourceboxHabits("", "doing")
	if err != nil {
		t.Fatal(err)
	}
	if len(habits) != 1 || habits[0].Action.Name != "Reading" ||
		habits[0].Habit.Category != "check" || len(habits[0].Checklists) != 1 ||
		habits[0].Checklists[0].Current != 1 {
		t.Fatalf("synced active habits = %+v", habits)
	}
}

func TestSyncSourceboxDataUsesCursorsAndMergesIncrementalExports(t *testing.T) {
	requestCounts := map[string]int{}
	queries := map[string][]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCounts[r.URL.Path]++
		queries[r.URL.Path] = append(queries[r.URL.Path], r.URL.Query().Get("updateTime"))
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/action/exportAll":
			if requestCounts[r.URL.Path] == 1 {
				fmt.Fprint(w, `[
{"record":{"id":"a1","name":"First","type":"record","state":"todo","createTime":"2026-11-24 09:00:00","updateTime":"2026-11-24 10:01:00"},"comments":[],"checklists":[]},
{"record":{"id":"a2","name":"Keep","type":"book","state":"todo","createTime":"2026-11-24 09:00:00","updateTime":"2026-11-24 10:00:00"},"comments":[],"checklists":[]}
]`)
			} else {
				fmt.Fprint(w, `[{"record":{"id":"a1","name":"Updated","type":"record","state":"done","createTime":"2026-11-24 09:00:00","updateTime":"2026-11-24 10:05:00"},"comments":[],"checklists":[]}]`)
			}
		case "/cmd/exportAll":
			if requestCounts[r.URL.Path] == 1 {
				fmt.Fprint(w, `[{"id":"c1","cmd":"git status","tags":["git"],"updateTime":"2026-11-24 10:02:00"}]`)
			} else {
				fmt.Fprint(w, `[]`)
			}
		case "/action/types":
			fmt.Fprint(w, `{"types":[{"id":"record","name":"Record","type":"record","createTime":"2026-11-24 10:00:00"}],"states":"todo,done"}`)
		case "/action/recommend":
			if requestCounts[r.URL.Path] == 1 {
				fmt.Fprint(w, `[{"id":"r1","dataId":"a1","table":"action","updateTime":"2026-11-24 10:03:00"}]`)
			} else {
				fmt.Fprint(w, `[]`)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	services := New(db)
	if err := services.SetBackendCredentials(server.URL, "tester", "secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := services.SyncSourceboxData(); err != nil {
		t.Fatal(err)
	}
	counts, err := services.SyncSourceboxData()
	if err != nil {
		t.Fatal(err)
	}
	if counts.Actions != 2 || counts.Commands != 1 || counts.Recommendations != 1 {
		t.Fatalf("incremental sync removed unchanged rows: %+v", counts)
	}
	actions, err := services.ListSourceboxActions("", 10)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, action := range actions {
		names[action.ID] = action.Name
	}
	if names["a1"] != "Updated" || names["a2"] != "Keep" {
		t.Fatalf("incremental action merge = %#v", names)
	}
	for _, endpoint := range []string{
		"/action/exportAll", "/cmd/exportAll", "/action/recommend",
	} {
		if len(queries[endpoint]) != 2 || queries[endpoint][0] != "" || queries[endpoint][1] == "" {
			t.Errorf("%s updateTime queries = %#v", endpoint, queries[endpoint])
		}
	}
	fullCounts, err := services.FullSyncSourceboxData()
	if err != nil {
		t.Fatal(err)
	}
	if fullCounts.Actions != 1 || fullCounts.Commands != 0 || fullCounts.Recommendations != 0 {
		t.Fatalf("full sync should replace server-backed datasets: %+v", fullCounts)
	}
	for _, endpoint := range []string{
		"/action/exportAll", "/cmd/exportAll", "/action/recommend",
	} {
		if len(queries[endpoint]) != 3 || queries[endpoint][2] != "" {
			t.Errorf("%s full sync query = %#v", endpoint, queries[endpoint])
		}
	}
	if requestCounts["/note/exportAll"] != 0 {
		t.Fatal("notes must not be downloaded as part of synchronization")
	}
	if requestCounts["/photo/exportAll"] != 0 {
		t.Fatal("photos must not be downloaded as part of synchronization")
	}
}

func TestSyncStopsBeforeDownloadWhenPendingChangePushFails(t *testing.T) {
	exportRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/action" {
			http.Error(w, "write rejected", http.StatusBadRequest)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/exportAll") {
			exportRequests++
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.EnqueueSourceboxActionSave(store.SourceboxAction{
		ID: "local-1", Name: "Offline", Type: "record", State: "todo",
	}); err != nil {
		t.Fatal(err)
	}
	services := New(db)
	if err := services.SetBackendCredentials(server.URL, "tester", "secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := services.SyncSourceboxData(); err == nil {
		t.Fatal("expected the failed push to abort synchronization")
	}
	pending, err := db.SourceboxPendingChanges()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || exportRequests != 0 {
		t.Fatalf("push failure should retain the change and block downloads: pending=%d exports=%d", len(pending), exportRequests)
	}
	actions, err := services.ListSourceboxActions("record", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Name != "Offline" {
		t.Fatalf("pending action was not merged into local reads: %+v", actions)
	}
}

func TestPushesPendingRecordCommentsAndChecklists(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.SaveSourceboxAction(store.SourceboxAction{
		ID: "record-1", Name: "Task", Type: "record", State: "todo",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.EnqueueSourceboxActionCommentSave(store.SourceboxActionComment{
		ID: "comment-1", ActionID: "record-1", Content: "Progress",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.EnqueueSourceboxChecklistSave(store.SourceboxChecklist{
		ID: "check-1", ActionID: "record-1", Content: "Review", Last: 2,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.EnqueueSourceboxChecklistDelete("check-1"); err != nil {
		t.Fatal(err)
	}
	services := New(db)
	if err := services.SetBackendURL(server.URL); err != nil {
		t.Fatal(err)
	}
	changes, err := db.SourceboxPendingChanges()
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range changes {
		if err := services.pushSourceboxChange(change); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"POST /action/comment/record-1",
		"POST /action/checklist/record-1",
		"DELETE /action/checklist/check-1",
	}
	if !reflect.DeepEqual(requests, want) {
		t.Fatalf("record detail push requests = %#v, want %#v", requests, want)
	}
}

func TestSyncPushesPendingChangesInQueueOrder(t *testing.T) {
	var pushed []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && r.URL.Path == "/action" {
			var action store.SourceboxAction
			if err := json.NewDecoder(r.Body).Decode(&action); err != nil {
				t.Error(err)
			}
			pushed = append(pushed, "save:"+action.ID)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodDelete && r.URL.Path == "/action/a1" {
			pushed = append(pushed, "delete:a1")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		switch r.URL.Path {
		case "/action/exportAll", "/cmd/exportAll":
			fmt.Fprint(w, `[]`)
		case "/action/types":
			fmt.Fprint(w, `{"types":[],"states":""}`)
		case "/action/recommend":
			fmt.Fprint(w, `[]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.EnqueueSourceboxActionSave(store.SourceboxAction{
		ID: "a1", Name: "Queued", Type: "record", State: "todo",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.EnqueueSourceboxActionDelete("a1"); err != nil {
		t.Fatal(err)
	}
	services := New(db)
	if err := services.SetBackendCredentials(server.URL, "tester", "secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := services.SyncSourceboxData(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pushed, []string{"save:a1", "delete:a1"}) {
		t.Fatalf("pending changes pushed out of order: %v", pushed)
	}
	pending, err := db.SourceboxPendingChanges()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending changes remain after successful push: %+v", pending)
	}
}

func TestDecodeRecommendationsAcceptsSingleAndWrappedObjects(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{name: "single record", body: `{"id":"r1","data_id":"a1","table_name":"action","deleted":true}`, want: 1},
		{name: "data envelope", body: `{"data":{"items":[{"id":"r1","dataId":"a1","table":"action"}]}}`, want: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recommendations, err := decodeRecommendations([]byte(test.body))
			if err != nil {
				t.Fatal(err)
			}
			if len(recommendations) != test.want {
				t.Fatalf("got %d recommendations, want %d", len(recommendations), test.want)
			}
			if recommendations[0].ID != "r1" || recommendations[0].DataID != "a1" ||
				recommendations[0].Table != "action" {
				t.Fatalf("unexpected recommendation: %+v", recommendations[0])
			}
			if test.name == "single record" && !recommendations[0].Deleted {
				t.Fatal("deleted marker was not decoded")
			}
		})
	}

	if _, err := decodeRecommendations([]byte(`{"message":"not recommendations"}`)); err == nil {
		t.Fatal("expected an unsupported response object to fail")
	}
}

func TestRecommendSourceboxActionPersistsBackendRecommendation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/action/recommend/action-1" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"recommend-1","dataId":"action-1","table":"action_record","deleted":false}`)
	}))
	defer server.Close()

	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	services := New(db)
	if err := services.SetBackendURL(server.URL); err != nil {
		t.Fatal(err)
	}

	if err := services.RecommendSourceboxAction("action-1"); err != nil {
		t.Fatal(err)
	}
	ids, err := services.ListRecommendedSourceboxActionIDs()
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "action-1" {
		t.Fatalf("recommended action IDs = %v, want [action-1]", ids)
	}
}

func TestSaveSourceboxCommandPersistsServerResponse(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/cmd" {
			http.NotFound(w, r)
			return
		}
		requests++
		var submitted store.SourceboxCommand
		if err := json.NewDecoder(r.Body).Decode(&submitted); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch requests {
		case 1:
			if submitted.Cmd != "echo new" || submitted.ID != nil {
				t.Errorf("unexpected new command: %+v", submitted)
			}
			fmt.Fprint(w, `{"id":"command-1","cmd":"echo new","alias":"@test","tags":["#test"],"remark":"saved","frequency":0}`)
		case 2:
			if submitted.Cmd != "echo updated" || submitted.ID == nil || *submitted.ID != "command-1" {
				t.Errorf("unexpected updated command: %+v", submitted)
			}
			fmt.Fprint(w, `{"id":"command-1","cmd":"echo updated","alias":"@test","tags":["#test"],"remark":"saved","frequency":2}`)
		}
	}))
	defer server.Close()

	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	services := New(db)
	if err := services.SetBackendCredentials(server.URL, "tester", "secret"); err != nil {
		t.Fatal(err)
	}
	saved, err := services.SaveSourceboxCommand(store.SourceboxCommand{Cmd: "echo new"})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == nil || *saved.ID != "command-1" || saved.Cmd != "echo new" {
		t.Fatalf("unexpected saved command: %+v", saved)
	}
	saved.Cmd = "echo updated"
	if _, err := services.SaveSourceboxCommand(saved); err != nil {
		t.Fatal(err)
	}
	commands, err := services.ListSourceboxCommands()
	if err != nil {
		t.Fatal(err)
	}
	if requests != 2 || len(commands) != 1 || commands[0].Cmd != "echo updated" {
		t.Fatalf("saved command was not cached: %+v", commands)
	}
}
