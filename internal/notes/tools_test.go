// SPDX-License-Identifier: MIT

package notes

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/rangertaha/ado-mcp/internal/server"
	"github.com/rangertaha/ado-mcp/internal/sevenpace"
)

const toolCountWithoutSevenPace = 10 // add,list,get,update,delete,summary,list_values,get_config,set_config,list_config
const toolCountWithSevenPace = toolCountWithoutSevenPace + 2

func TestToday(t *testing.T) {
	got := today()
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(got) {
		t.Errorf("today() = %q, want YYYY-MM-DD format", got)
	}
}

func TestRegisterTools_NilStore(t *testing.T) {
	s := server.New("test", "0.0.0", false)
	// Must be a no-op (no panic, no tools registered) when store is nil.
	RegisterTools(s, nil, nil)
	if s.ToolCount() != 0 {
		t.Errorf("ToolCount() = %d, want 0 for nil store", s.ToolCount())
	}
	if len(s.Toolsets()) != 0 {
		t.Errorf("Toolsets() = %v, want none for nil store", s.Toolsets())
	}
}

func TestRegisterTools_RegistersToolset(t *testing.T) {
	store := openTemp(t)
	s := server.New("test", "0.0.0", false)
	RegisterTools(s, store, nil)
	if s.ToolCount() != toolCountWithoutSevenPace {
		t.Errorf("ToolCount() = %d, want %d", s.ToolCount(), toolCountWithoutSevenPace)
	}
	found := false
	for _, ts := range s.Toolsets() {
		if ts == Name {
			found = true
		}
	}
	if !found {
		t.Errorf("Toolsets() = %v, want it to include %q", s.Toolsets(), Name)
	}
}

func TestRegisterTools_RegistersSevenPaceSyncWhenClientGiven(t *testing.T) {
	store := openTemp(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	sp, err := sevenpace.NewClient(srv.URL, srv.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}

	s := server.New("test", "0.0.0", false)
	RegisterTools(s, store, sp)
	if s.ToolCount() != toolCountWithSevenPace {
		t.Errorf("ToolCount() = %d, want %d", s.ToolCount(), toolCountWithSevenPace)
	}
}

func TestHandlers_Add(t *testing.T) {
	store := openTemp(t)
	h := &handlers{store: store}

	_, out, err := h.add(context.Background(), nil, AddInput{
		Summary: "did a thing", Project: "Core", Env: "staging",
		Start: "2026-06-29T09:00:00Z", Stop: "2026-06-29T09:15:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.ID == 0 {
		t.Fatal("expected an assigned ID")
	}
	if out.Date != today() {
		t.Errorf("Date = %q, want today() = %q (default when Date omitted)", out.Date, today())
	}
	if out.Summary != "did a thing" || out.Project != "Core" || out.Env != "staging" {
		t.Errorf("got %+v", out)
	}
	if out.Start == nil || out.Stop == nil {
		t.Errorf("start/stop not set: %+v", out)
	}

	// Explicit date is respected.
	_, out2, err := h.add(context.Background(), nil, AddInput{Summary: "past work", Date: "2026-01-02"})
	if err != nil {
		t.Fatal(err)
	}
	if out2.Date != "2026-01-02" {
		t.Errorf("Date = %q, want 2026-01-02", out2.Date)
	}

	// Invalid start/stop is rejected.
	_, _, err = h.add(context.Background(), nil, AddInput{Summary: "bad time", Start: "not-a-time"})
	if err == nil {
		t.Error("expected error for unparseable start time")
	}

	// Row is retrievable via the store directly.
	got, err := store.Get(out.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Summary != "did a thing" {
		t.Errorf("Get after add: %+v", got)
	}
}

func TestHandlers_List(t *testing.T) {
	store := openTemp(t)
	h := &handlers{store: store}

	_, _ = store.Add(&Note{Date: "2026-06-28", Summary: "a"})
	_, _ = store.Add(&Note{Date: "2026-06-29", Summary: "b"})

	_, out, err := h.list(context.Background(), nil, ListInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 || len(out.Items) != 2 {
		t.Errorf("list = %+v, want 2 items", out)
	}

	_, filtered, err := h.list(context.Background(), nil, ListInput{Date: "2026-06-28"})
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Count != 1 || filtered.Items[0].Summary != "a" {
		t.Errorf("filtered list = %+v", filtered)
	}
}

func TestHandlers_Get(t *testing.T) {
	store := openTemp(t)
	h := &handlers{store: store}

	added, _ := store.Add(&Note{Date: "2026-06-29", Summary: "gettable"})

	_, out, err := h.get(context.Background(), nil, IDInput{ID: added.ID})
	if err != nil {
		t.Fatal(err)
	}
	if out.Summary != "gettable" {
		t.Errorf("got %+v", out)
	}

	_, _, err = h.get(context.Background(), nil, IDInput{ID: 99999})
	if err == nil {
		t.Error("expected an error getting a nonexistent note")
	}
}

func TestHandlers_Update(t *testing.T) {
	store := openTemp(t)
	h := &handlers{store: store}

	added, _ := store.Add(&Note{Date: "2026-06-29", Summary: "original", Project: "Core"})

	newSummary := "revised"
	newEnv := "prod"
	newStop := "2026-06-29T11:00:00Z"
	_, out, err := h.update(context.Background(), nil, UpdateInput{
		ID: added.ID, Summary: &newSummary, Env: &newEnv, Stop: &newStop,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Summary != "revised" || out.Env != "prod" || out.Stop == nil {
		t.Errorf("update not applied: %+v", out)
	}

	// Verify persisted via the store directly.
	got, err := store.Get(added.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Summary != "revised" || got.Env != "prod" {
		t.Errorf("Get after update: %+v", got)
	}

	// Omitted fields are unchanged with a no-op update.
	_, out2, err := h.update(context.Background(), nil, UpdateInput{ID: added.ID})
	if err != nil {
		t.Fatal(err)
	}
	if out2.Summary != "revised" || out2.Env != "prod" {
		t.Errorf("no-op update changed fields: %+v", out2)
	}

	// Invalid time is rejected.
	badTime := "not-a-time"
	_, _, err = h.update(context.Background(), nil, UpdateInput{ID: added.ID, Start: &badTime})
	if err == nil {
		t.Error("expected error for unparseable start time")
	}
}

func TestHandlers_Delete(t *testing.T) {
	store := openTemp(t)
	h := &handlers{store: store}

	added, _ := store.Add(&Note{Date: "2026-06-29", Summary: "to be deleted"})

	_, _, err := h.delete(context.Background(), nil, IDInput{ID: added.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(added.ID); err == nil {
		t.Error("expected note to be gone after delete")
	}

	// Deleting again reports not-found.
	_, _, err = h.delete(context.Background(), nil, IDInput{ID: added.ID})
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("delete of missing note = %v, want ErrRecordNotFound", err)
	}
}

func TestHandlers_Summary(t *testing.T) {
	store := openTemp(t)
	h := &handlers{store: store}

	s1 := "2026-06-28T09:00:00Z"
	e1 := "2026-06-28T10:00:00Z"
	_, _, _ = h.add(context.Background(), nil, AddInput{Date: "2026-06-28", Summary: "a", Project: "Core", Start: s1, Stop: e1})
	s2 := "2026-06-29T09:00:00Z"
	e2 := "2026-06-29T09:30:00Z"
	_, _, _ = h.add(context.Background(), nil, AddInput{Date: "2026-06-29", Summary: "b", Project: "Core", Start: s2, Stop: e2})

	_, out, err := h.summary(context.Background(), nil, SummaryInput{From: "2026-06-28", To: "2026-06-29"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Notes != 2 || out.TotalMinutes != 90 {
		t.Errorf("summary = %+v", out)
	}
}

func TestHandlers_ListValues(t *testing.T) {
	store := openTemp(t)
	h := &handlers{store: store}

	_, _ = store.Add(&Note{Date: "2026-06-29", Summary: "a", Service: "api"})
	_, _ = store.Add(&Note{Date: "2026-06-29", Summary: "b", Service: "worker"})

	_, out, err := h.listValues(context.Background(), nil, ListValuesInput{Field: "service"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 {
		t.Errorf("listValues = %+v, want 2", out)
	}

	_, _, err = h.listValues(context.Background(), nil, ListValuesInput{Field: "bogus"})
	if err == nil {
		t.Error("expected error for unknown field")
	}
}

func TestHandlers_Config(t *testing.T) {
	store := openTemp(t)
	h := &handlers{store: store}

	_, got, err := h.getConfig(context.Background(), nil, ConfigKeyInput{Key: "default_project"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Value != "" {
		t.Errorf("expected empty for unset key, got %+v", got)
	}

	_, set, err := h.setConfig(context.Background(), nil, SetConfigInput{Key: "default_project", Value: "Core"})
	if err != nil {
		t.Fatal(err)
	}
	if set.Value != "Core" {
		t.Errorf("setConfig = %+v", set)
	}

	_, got2, err := h.getConfig(context.Background(), nil, ConfigKeyInput{Key: "default_project"})
	if err != nil {
		t.Fatal(err)
	}
	if got2.Value != "Core" {
		t.Errorf("getConfig after set = %+v", got2)
	}

	_, list, err := h.listConfig(context.Background(), nil, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	if list.Count != 1 {
		t.Errorf("listConfig = %+v, want 1", list)
	}
}

func TestDBPath(t *testing.T) {
	got := DBPath("/some/data/dir")
	want := "/some/data/dir/ado-mcp.db"
	if got != want {
		t.Errorf("DBPath() = %q, want %q", got, want)
	}
}

// --- 7pace sync ---

func newTestHandlersWithSevenPace(t *testing.T, h http.HandlerFunc) (*handlers, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	sp, err := sevenpace.NewClient(srv.URL, srv.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	return &handlers{store: openTemp(t), sp: sp}, srv
}

func TestHandlers_PushSevenPace_SendsDateStartStopSummaryOnly(t *testing.T) {
	var gotBody string
	h, srv := newTestHandlersWithSevenPace(t, func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(b)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"id":"wl-1"}`))
	})
	defer srv.Close()

	n, err := h.store.Add(&Note{
		Date: "2026-06-29", Summary: "deployed the service", Body: "full details", Project: "should-not-be-sent",
		Start: timePtr(t, "2026-06-29T09:00:00Z"), Stop: timePtr(t, "2026-06-29T10:00:00Z"),
	})
	if err != nil {
		t.Fatal(err)
	}

	_, out, err := h.pushSevenPace(context.Background(), nil, PushSevenPaceInput{ID: n.ID})
	if err != nil {
		t.Fatal(err)
	}
	if out.NoteID != n.ID {
		t.Errorf("NoteID = %d, want %d", out.NoteID, n.ID)
	}
	if !strings.Contains(gotBody, `"comment":"deployed the service"`) {
		t.Errorf("body = %s, want summary as comment", gotBody)
	}
	if !strings.Contains(gotBody, `"length":3600`) {
		t.Errorf("body = %s, want length=3600 (60 min)", gotBody)
	}
	if strings.Contains(gotBody, "full details") || strings.Contains(gotBody, "should-not-be-sent") {
		t.Errorf("body = %s, must not include note body or project", gotBody)
	}
}

func TestHandlers_PushSevenPace_RequiresStartAndStop(t *testing.T) {
	h, srv := newTestHandlersWithSevenPace(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be called when start/stop are missing")
	})
	defer srv.Close()

	n, _ := h.store.Add(&Note{Date: "2026-06-29", Summary: "no time range"})

	_, _, err := h.pushSevenPace(context.Background(), nil, PushSevenPaceInput{ID: n.ID})
	if err == nil {
		t.Error("expected error when note has no start/stop")
	}
}

func TestHandlers_PushSevenPace_RejectsNonPositiveDuration(t *testing.T) {
	h, srv := newTestHandlersWithSevenPace(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be called when stop is not after start")
	})
	defer srv.Close()

	// Stop before start: a negative duration must never be pushed as a
	// worklog to a live 7pace account.
	n, _ := h.store.Add(&Note{
		Date: "2026-06-29", Summary: "backwards range",
		Start: timePtr(t, "2026-06-29T10:00:00Z"), Stop: timePtr(t, "2026-06-29T09:00:00Z"),
	})
	if _, _, err := h.pushSevenPace(context.Background(), nil, PushSevenPaceInput{ID: n.ID}); err == nil {
		t.Error("expected error when stop is before start")
	}

	// Stop equal to start: zero duration is also not a valid worklog.
	n2, _ := h.store.Add(&Note{
		Date: "2026-06-29", Summary: "instant",
		Start: timePtr(t, "2026-06-29T09:00:00Z"), Stop: timePtr(t, "2026-06-29T09:00:00Z"),
	})
	if _, _, err := h.pushSevenPace(context.Background(), nil, PushSevenPaceInput{ID: n2.ID}); err == nil {
		t.Error("expected error when stop equals start (zero duration)")
	}
}

func TestHandlers_PullSevenPace_CreatesNotesFromWorkLogs(t *testing.T) {
	h, srv := newTestHandlersWithSevenPace(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"value":[
			{"Timestamp":"2026-06-29T09:00:00Z","Length":3600,"Comment":"worked on the thing"},
			{"Timestamp":"not-a-valid-timestamp","Length":100,"Comment":"unparseable"}
		]}`))
	})
	defer srv.Close()

	_, out, err := h.pullSevenPace(context.Background(), nil, PullSevenPaceInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Pulled != 2 {
		t.Errorf("Pulled = %d, want 2", out.Pulled)
	}
	if out.Skipped != 1 {
		t.Errorf("Skipped = %d, want 1 (unparseable timestamp)", out.Skipped)
	}
	if len(out.Created) != 1 || out.Created[0].Summary != "worked on the thing" {
		t.Errorf("Created = %+v", out.Created)
	}
	if out.Created[0].Date != "2026-06-29" {
		t.Errorf("Date = %q, want 2026-06-29", out.Created[0].Date)
	}
}

// If saving one worklog as a note fails, pullSevenPace must keep processing
// the rest and report the failure in the output rather than aborting the
// whole call: an all-or-nothing abort would discard which worklogs had
// already been saved, and the caller has no way to retry only the failures
// (there's no 7pace record ID to dedupe against), so a naive re-run of the
// same filter would recreate the ones that already succeeded as duplicates.
func TestHandlers_PullSevenPace_ContinuesPastPerRecordFailures(t *testing.T) {
	h, srv := newTestHandlersWithSevenPace(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"value":[
			{"Timestamp":"2026-06-29T09:00:00Z","Length":3600,"Comment":"first"},
			{"Timestamp":"2026-06-29T10:00:00Z","Length":1800,"Comment":"second"}
		]}`))
	})
	defer srv.Close()

	sqlDB, err := h.store.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}

	_, out, err := h.pullSevenPace(context.Background(), nil, PullSevenPaceInput{})
	if err != nil {
		t.Fatalf("pullSevenPace returned a top-level error: %v", err)
	}
	if len(out.Errors) != 2 {
		t.Fatalf("Errors = %+v, want 2 entries (one per worklog whose Add failed)", out.Errors)
	}
	if len(out.Created) != 0 {
		t.Errorf("Created = %+v, want none", out.Created)
	}
}

func timePtr(t *testing.T, s string) *time.Time {
	t.Helper()
	tm := mustTime(t, s)
	return &tm
}
