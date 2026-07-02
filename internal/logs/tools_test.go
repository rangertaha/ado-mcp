// SPDX-License-Identifier: MIT

package logs

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"gorm.io/gorm"

	"github.com/rangertaha/ado-mcp/internal/server"
)

func TestToday(t *testing.T) {
	got := today()
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(got) {
		t.Errorf("today() = %q, want YYYY-MM-DD format", got)
	}
}

func TestRegisterTools_NilStore(t *testing.T) {
	s := server.New("test", "0.0.0", false)
	// Must be a no-op (no panic, no tools registered) when store is nil.
	RegisterTools(s, nil)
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
	RegisterTools(s, store)
	if s.ToolCount() != 6 {
		t.Errorf("ToolCount() = %d, want 6", s.ToolCount())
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

func TestHandlers_Add(t *testing.T) {
	store := openTemp(t)
	h := &handlers{store: store}

	_, out, err := h.add(context.Background(), nil, AddInput{Summary: "did a thing", Minutes: 15})
	if err != nil {
		t.Fatal(err)
	}
	if out.ID == 0 {
		t.Fatal("expected an assigned ID")
	}
	if out.Date != today() {
		t.Errorf("Date = %q, want today() = %q (default when Date omitted)", out.Date, today())
	}
	if out.Summary != "did a thing" || out.Minutes != 15 {
		t.Errorf("got %+v", out)
	}

	// Explicit date is respected.
	_, out2, err := h.add(context.Background(), nil, AddInput{Summary: "past work", Date: "2026-01-02"})
	if err != nil {
		t.Fatal(err)
	}
	if out2.Date != "2026-01-02" {
		t.Errorf("Date = %q, want 2026-01-02", out2.Date)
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

	_, _ = store.Add(&Entry{Date: "2026-06-28", Summary: "a"})
	_, _ = store.Add(&Entry{Date: "2026-06-29", Summary: "b"})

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

	added, _ := store.Add(&Entry{Date: "2026-06-29", Summary: "gettable"})

	_, out, err := h.get(context.Background(), nil, IDInput{ID: added.ID})
	if err != nil {
		t.Fatal(err)
	}
	if out.Summary != "gettable" {
		t.Errorf("got %+v", out)
	}

	_, _, err = h.get(context.Background(), nil, IDInput{ID: 99999})
	if err == nil {
		t.Error("expected an error getting a nonexistent entry")
	}
}

func TestHandlers_Update(t *testing.T) {
	store := openTemp(t)
	h := &handlers{store: store}

	added, _ := store.Add(&Entry{Date: "2026-06-29", Summary: "original", Minutes: 10})

	newSummary := "revised"
	newMinutes := 45
	ticketCreated := true
	_, out, err := h.update(context.Background(), nil, UpdateInput{
		ID:            added.ID,
		Summary:       &newSummary,
		Minutes:       &newMinutes,
		TicketCreated: &ticketCreated,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Summary != "revised" || out.Minutes != 45 || !out.TicketCreated {
		t.Errorf("update not applied: %+v", out)
	}

	// Verify persisted via the store directly.
	got, err := store.Get(added.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Summary != "revised" || got.Minutes != 45 || !got.TicketCreated {
		t.Errorf("Get after update: %+v", got)
	}

	// Omitted fields are unchanged with a no-op update.
	_, out2, err := h.update(context.Background(), nil, UpdateInput{ID: added.ID})
	if err != nil {
		t.Fatal(err)
	}
	if out2.Summary != "revised" || out2.Minutes != 45 {
		t.Errorf("no-op update changed fields: %+v", out2)
	}
}

func TestHandlers_Delete(t *testing.T) {
	store := openTemp(t)
	h := &handlers{store: store}

	added, _ := store.Add(&Entry{Date: "2026-06-29", Summary: "to be deleted"})

	_, _, err := h.delete(context.Background(), nil, IDInput{ID: added.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(added.ID); err == nil {
		t.Error("expected entry to be gone after delete")
	}

	// Deleting again reports not-found.
	_, _, err = h.delete(context.Background(), nil, IDInput{ID: added.ID})
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("delete of missing entry = %v, want ErrRecordNotFound", err)
	}
}

func TestHandlers_Summary(t *testing.T) {
	store := openTemp(t)
	h := &handlers{store: store}

	_, _ = store.Add(&Entry{Date: "2026-06-28", Summary: "a", Minutes: 60, Project: "Core", TicketCreated: true})
	_, _ = store.Add(&Entry{Date: "2026-06-29", Summary: "b", Minutes: 30, Project: "Core", HoursLogged: true})

	_, out, err := h.summary(context.Background(), nil, SummaryInput{From: "2026-06-28", To: "2026-06-29"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Entries != 2 || out.TotalMinutes != 90 {
		t.Errorf("summary = %+v", out)
	}
	if out.TicketsCreated != 1 || out.HoursLogged != 1 {
		t.Errorf("summary flags = %+v", out)
	}
}

func TestDBPath(t *testing.T) {
	got := DBPath("/some/data/dir")
	want := "/some/data/dir/ado-mcp.db"
	if got != want {
		t.Errorf("DBPath() = %q, want %q", got, want)
	}
}
