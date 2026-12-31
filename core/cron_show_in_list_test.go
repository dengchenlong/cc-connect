package core

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestCronJob_ShowInListKeepsCompletedRunVisibleInList(t *testing.T) {
	p := &silentEmptyPlatform{stubPlatformEngine{n: "test"}}
	agent := &issue1077Agent{resultAgent: &resultAgent{session: newResultAgentSession("brief done")}}
	storePath := filepath.Join(t.TempDir(), "sessions.json")
	e := NewEngine("test", agent, []Platform{p}, storePath, LangEnglish)
	defer e.cancel()
	key := "test:cron-visible"
	job := &CronJob{ID: "daily-visible", SessionKey: key, Prompt: "prepare brief", SessionMode: "new_per_run", Mute: true, ShowInList: true}
	if err := e.ExecuteCronJob(job); err != nil {
		t.Fatal(err)
	}
	listed, err := e.listCommandSessions(agent, e.sessions, key)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range listed {
		if s.ID == "result-session" {
			found = true
		}
	}
	if !found {
		t.Fatalf("completed cron run with show_in_list=true was hidden from /list: %+v", listed)
	}
	for _, s := range e.sessions.ListSessions(key) {
		if s.GetAgentSessionID() == "result-session" {
			if s.HiddenFromList {
				t.Fatal("completed cron run with show_in_list=true must not be marked HiddenFromList")
			}
		}
	}
	reloaded := NewSessionManager(storePath)
	if _, hidden := reloaded.HiddenAgentSessionIDs()["result-session"]; hidden {
		t.Fatal("completed cron run with show_in_list=true was persisted as hidden")
	}
}

func TestCronStore_UpdateShowInList(t *testing.T) {
	dir := t.TempDir()
	store, err := NewCronStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	job := &CronJob{ID: "j1", Project: "p", SessionKey: "test:chat", CronExpr: "0 9 * * *", Prompt: "hi", Enabled: true}
	if err := store.Add(job); err != nil {
		t.Fatal(err)
	}
	if !store.Update("j1", "show_in_list", true) {
		t.Fatal("Update(show_in_list) returned false")
	}
	if got := store.Get("j1"); got == nil || !got.ShowInList {
		t.Fatalf("ShowInList = %v, want true", got)
	}
	reloaded, err := NewCronStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Get("j1"); got == nil || !got.ShowInList {
		t.Fatalf("ShowInList not persisted: %+v", got)
	}
}

func TestHandleCronAdd_ShowInListFlowsIntoJob(t *testing.T) {
	store, err := NewCronStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	scheduler := NewCronScheduler(store)
	api := &APIServer{engines: map[string]*Engine{}, cron: scheduler}

	body, err := json.Marshal(map[string]any{
		"project":      "test",
		"session_key":  "test:chat",
		"cron_expr":    "0 9 * * *",
		"prompt":       "hi",
		"show_in_list": true,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/cron/add", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	api.handleCronAdd(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	jobs := store.List()
	if len(jobs) != 1 || !jobs[0].ShowInList {
		t.Fatalf("jobs = %+v, want one job with ShowInList=true", jobs)
	}
}
