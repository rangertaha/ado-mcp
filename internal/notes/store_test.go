// SPDX-License-Identifier: MIT

package notes

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"gorm.io/gorm"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// Open must cap the connection pool at one connection: SQLite allows only a
// single writer at a time, and without this cap, concurrent MCP tool calls
// hit sporadic "database is locked" errors under load instead of simply
// queuing through GORM's single connection (found by review, reproduced with
// a concurrent-goroutine stress test at ~50 concurrent writers).
func TestOpen_LimitsToSingleConnection(t *testing.T) {
	s := openTemp(t)
	sqlDB, err := s.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if got := sqlDB.Stats().MaxOpenConnections; got != 1 {
		t.Errorf("MaxOpenConnections = %d, want 1", got)
	}
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	tm, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("parsing time %q: %v", s, err)
	}
	return tm
}

func TestStore_AddGet(t *testing.T) {
	s := openTemp(t)
	start := mustTime(t, "2026-06-29T09:00:00Z")
	stop := mustTime(t, "2026-06-29T10:30:00Z")
	n, err := s.Add(&Note{
		Date: "2026-06-29", Start: &start, Stop: &stop,
		Summary: "Fixed the parser", Project: "Core", Env: "staging",
		Service: "api", Version: "1.2.3", Repo: "core-svc", Branch: "main",
		Users: "ada,bo",
	})
	if err != nil {
		t.Fatal(err)
	}
	if n.ID == 0 {
		t.Fatal("expected an assigned ID")
	}
	got, err := s.Get(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Summary != "Fixed the parser" || got.Project != "Core" || got.Env != "staging" {
		t.Errorf("got %+v", got)
	}
	if got.Start == nil || !got.Start.Equal(start) || got.Stop == nil || !got.Stop.Equal(stop) {
		t.Errorf("start/stop = %+v/%+v, want %v/%v", got.Start, got.Stop, start, stop)
	}
	if got.Users != "ada,bo" {
		t.Errorf("users = %q", got.Users)
	}
}

func TestStore_ListFilters(t *testing.T) {
	s := openTemp(t)
	_, _ = s.Add(&Note{Date: "2026-06-28", Summary: "a", Project: "Core", Users: "ada"})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "b", Project: "Web", Users: "bo"})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "deploy the c service", Project: "Core", Env: "prod", Users: "ada,bo"})

	// Exact date.
	day, err := s.List(ListFilter{Date: "2026-06-29"})
	if err != nil {
		t.Fatal(err)
	}
	if len(day) != 2 {
		t.Errorf("date filter returned %d, want 2", len(day))
	}

	// Range.
	rng, _ := s.List(ListFilter{From: "2026-06-28", To: "2026-06-28"})
	if len(rng) != 1 || rng[0].Summary != "a" {
		t.Errorf("range filter = %+v", rng)
	}

	// Dimension filters.
	byProject, _ := s.List(ListFilter{Project: "Core"})
	if len(byProject) != 2 {
		t.Errorf("project filter returned %d, want 2", len(byProject))
	}
	byEnv, _ := s.List(ListFilter{Env: "prod"})
	if len(byEnv) != 1 || byEnv[0].Summary != "deploy the c service" {
		t.Errorf("env filter = %+v", byEnv)
	}
	byUser, _ := s.List(ListFilter{User: "bo"})
	if len(byUser) != 2 {
		t.Errorf("user filter returned %d, want 2", len(byUser))
	}

	// Free-text search over summary.
	search, _ := s.List(ListFilter{Search: "deploy"})
	if len(search) != 1 || search[0].Project != "Core" && search[0].Env != "prod" {
		t.Errorf("search filter = %+v", search)
	}
}

func TestStore_ListFilter_SearchMatchesBody(t *testing.T) {
	s := openTemp(t)
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "short", Body: "a detailed postmortem of the outage"})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "unrelated"})

	out, err := s.List(ListFilter{Search: "postmortem"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Summary != "short" {
		t.Errorf("body search = %+v", out)
	}
}

// SQLite's LIKE treats '%' and '_' in the pattern as wildcards. A literal
// search term containing either must not spuriously match unrelated rows --
// found by review, since the filter previously built its LIKE pattern from
// the caller's substring without escaping it.
func TestStore_ListFilter_SearchEscapesLikeWildcards(t *testing.T) {
	s := openTemp(t)
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "progress 50%_done"})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "progressX50Xdone unrelated"})

	out, err := s.List(ListFilter{Search: "50%_done"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Summary != "progress 50%_done" {
		t.Errorf("search with literal %%/_ = %+v, want only the exact match", out)
	}
}

func TestStore_ListFilter_UserEscapesLikeWildcards(t *testing.T) {
	s := openTemp(t)
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "a", Users: "bob_smith"})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "b", Users: "bobXsmith"})

	out, err := s.List(ListFilter{User: "bob_smith"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Users != "bob_smith" {
		t.Errorf("user filter with literal _ = %+v, want only the exact match", out)
	}
}

// The user filter matches whole identities in the comma-separated list, not
// substrings of them: "bo" must not match a note whose only user is "bob".
func TestStore_ListFilter_UserMatchesWholeIdentity(t *testing.T) {
	s := openTemp(t)
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "a", Users: "bob"})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "b", Users: "ada, bo"})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "c", Users: "bo ,cy"})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "d", Users: "bo"})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "e", Users: "abo,bobo"})

	out, err := s.List(ListFilter{User: "bo"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, n := range out {
		got[n.Summary] = true
	}
	if len(out) != 3 || !got["b"] || !got["c"] || !got["d"] {
		t.Errorf("user filter bo = %+v, want notes b, c and d only", out)
	}
}

func TestStore_Update(t *testing.T) {
	s := openTemp(t)
	n, _ := s.Add(&Note{Date: "2026-06-29", Summary: "work", Project: "Core"})

	updated, err := s.Update(n.ID, map[string]any{"env": "prod", "summary": "work (updated)"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Env != "prod" || updated.Summary != "work (updated)" {
		t.Errorf("update not applied: %+v", updated)
	}
	// Other fields preserved.
	if updated.Project != "Core" {
		t.Errorf("update clobbered fields: %+v", updated)
	}
}

func TestStore_ListValues(t *testing.T) {
	s := openTemp(t)
	_, _ = s.Add(&Note{Date: "2026-06-28", Summary: "a", Project: "Core", Users: "ada, bo"})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "b", Project: "Web", Users: "bo,cy"})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "c", Project: "Core"})

	projects, err := s.ListValues("project")
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 2 || projects[0] != "Core" || projects[1] != "Web" {
		t.Errorf("projects = %v", projects)
	}

	users, err := s.ListValues("users")
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 3 || users[0] != "ada" || users[1] != "bo" || users[2] != "cy" {
		t.Errorf("users = %v, want deduped [ada bo cy]", users)
	}

	if _, err := s.ListValues("bogus"); err == nil {
		t.Error("expected error for unknown field")
	}
}

func TestStore_Summarize(t *testing.T) {
	s := openTemp(t)
	s1 := mustTime(t, "2026-06-28T09:00:00Z")
	e1 := mustTime(t, "2026-06-28T10:00:00Z") // 60 min
	s2 := mustTime(t, "2026-06-29T09:00:00Z")
	e2 := mustTime(t, "2026-06-29T09:30:00Z") // 30 min
	s3 := mustTime(t, "2026-06-29T09:00:00Z")
	e3 := mustTime(t, "2026-06-29T10:30:00Z") // 90 min
	_, _ = s.Add(&Note{Date: "2026-06-28", Summary: "a", Project: "Core", Start: &s1, Stop: &e1})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "b", Project: "Core", Start: &s2, Stop: &e2})
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "c", Project: "Web", Start: &s3, Stop: &e3})

	sum, err := s.Summarize(ListFilter{From: "2026-06-28", To: "2026-06-29"})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Notes != 3 || sum.TotalMinutes != 180 || sum.TotalHours != 3 {
		t.Errorf("totals = %+v", sum)
	}
	if len(sum.ByDate) != 2 || sum.ByDate[0].Key != "2026-06-29" || sum.ByDate[0].Minutes != 120 {
		t.Errorf("byDate = %+v", sum.ByDate)
	}
	// Core (90) and Web (90) tie on minutes; Core sorts first alphabetically.
	if len(sum.ByProject) != 2 || sum.ByProject[0].Key != "Core" || sum.ByProject[0].Minutes != 90 {
		t.Errorf("byProject = %+v", sum.ByProject)
	}
}

func TestStore_Summarize_NoStartStopIsZeroMinutes(t *testing.T) {
	s := openTemp(t)
	_, _ = s.Add(&Note{Date: "2026-06-29", Summary: "no time range", Project: "Core"})

	sum, err := s.Summarize(ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Notes != 1 || sum.TotalMinutes != 0 {
		t.Errorf("totals = %+v", sum)
	}
}

func TestStore_Delete(t *testing.T) {
	s := openTemp(t)
	n, _ := s.Add(&Note{Date: "2026-06-29", Summary: "x"})
	if err := s.Delete(n.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(n.ID); err == nil {
		t.Error("expected error getting a deleted note")
	}
}

func TestStore_DeleteMissingReturnsNotFound(t *testing.T) {
	s := openTemp(t)
	// Deleting an ID that never existed must report not-found rather than
	// silently succeeding (GORM treats a zero-row delete as success).
	if err := s.Delete(999); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("expected ErrRecordNotFound, got %v", err)
	}
}

func TestStore_Config(t *testing.T) {
	s := openTemp(t)

	v, err := s.GetConfig("default_project")
	if err != nil {
		t.Fatal(err)
	}
	if v != "" {
		t.Errorf("expected empty for unset key, got %q", v)
	}

	if err := s.SetConfig("default_project", "Core"); err != nil {
		t.Fatal(err)
	}
	v, err = s.GetConfig("default_project")
	if err != nil {
		t.Fatal(err)
	}
	if v != "Core" {
		t.Errorf("got %q, want Core", v)
	}

	// Overwrite (exercises the upsert path, not just insert).
	if err := s.SetConfig("default_project", "Web"); err != nil {
		t.Fatal(err)
	}
	v, _ = s.GetConfig("default_project")
	if v != "Web" {
		t.Errorf("got %q after overwrite, want Web", v)
	}

	if err := s.SetConfig("default_env", "staging"); err != nil {
		t.Fatal(err)
	}
	all, err := s.ListConfig()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Errorf("ListConfig = %+v, want 2 entries", all)
	}
}
