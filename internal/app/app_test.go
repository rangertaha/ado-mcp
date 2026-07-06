// SPDX-License-Identifier: MIT

package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rangertaha/ado-mcp/internal/config"
	"github.com/rangertaha/ado-mcp/internal/notes"
)

// testConfig builds a minimal valid *config.Config backed by a temp directory,
// with no real network access required to construct the server.
func testConfig(t *testing.T) *config.Config {
	t.Helper()
	home := t.TempDir()
	return &config.Config{
		OrgURL:  "https://dev.azure.com/testorg",
		PAT:     "fake-pat",
		HomeDir: home,
		DataDir: filepath.Join(home, "data"),
	}
}

func TestAssemble_BuildsServerAndCleanup(t *testing.T) {
	cfg := testConfig(t)

	srv, cleanup, err := Assemble(cfg, "test-version")
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if srv == nil {
		t.Fatal("Assemble returned a nil server")
	}
	if cleanup == nil {
		t.Fatal("Assemble returned a nil cleanup func")
	}

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("cleanup panicked: %v", r)
		}
	}()
	cleanup()
}

func TestToolsets_NoDuplicateNames(t *testing.T) {
	ts := toolsets()
	if len(ts) == 0 {
		t.Fatal("toolsets() returned an empty slice")
	}

	seen := make(map[string]bool, len(ts))
	for _, t2 := range ts {
		if t2.Name == "" {
			t.Error("toolset with empty Name")
		}
		if t2.Register == nil {
			t.Errorf("toolset %q has a nil Register func", t2.Name)
		}
		if seen[t2.Name] {
			t.Errorf("duplicate toolset name: %q", t2.Name)
		}
		seen[t2.Name] = true
	}
}

// registeredToolNames connects to srv over an in-memory transport and returns
// the set of tool names it actually exposes.
func registeredToolNames(t *testing.T, srv interface {
	Connect(ctx context.Context, transport mcp.Transport) (*mcp.ServerSession, error)
}) map[string]bool {
	t.Helper()
	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()

	serverSession, err := srv.Connect(ctx, st)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer func() { _ = serverSession.Close() }()

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	clientSession, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client Connect: %v", err)
	}
	defer func() { _ = clientSession.Close() }()

	tools, err := clientSession.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	names := make(map[string]bool, len(tools.Tools))
	for _, tl := range tools.Tools {
		names[tl.Name] = true
	}
	return names
}

// TestAssemble_NotesSevenPaceSyncIndependentOfSevenPaceToolsetFilter guards
// against a regression where the notes<->7pace sync tools were only wired up
// when the separate "sevenpace" toolset was also enabled via ADO_TOOLSETS,
// contradicting the documented "only registered when 7pace is configured"
// behavior: a user running with ADO_TOOLSETS=notes (deliberately excluding
// the raw sevenpace_* tools) but valid 7pace credentials should still get
// notes_push_sevenpace/notes_pull_sevenpace, while sevenpace_* itself stays
// hidden.
func TestAssemble_NotesSevenPaceSyncIndependentOfSevenPaceToolsetFilter(t *testing.T) {
	cfg := testConfig(t)
	cfg.SevenPaceOrg = "testorg"
	cfg.SevenPaceToken = "faketoken"
	cfg.Toolsets = []string{"notes"} // deliberately excludes "sevenpace"

	srv, cleanup, err := Assemble(cfg, "test-version")
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	defer cleanup()

	names := registeredToolNames(t, srv)
	if !names["notes_push_sevenpace"] {
		t.Error("expected notes_push_sevenpace to be registered when 7pace is configured, regardless of the sevenpace toolset filter")
	}
	if !names["notes_pull_sevenpace"] {
		t.Error("expected notes_pull_sevenpace to be registered when 7pace is configured, regardless of the sevenpace toolset filter")
	}
	if names["sevenpace_list_worklogs"] {
		t.Error("expected sevenpace_list_worklogs NOT to be registered since the sevenpace toolset is filtered out")
	}
}

// If DataDir can't be resolved, OpenJournal must fail rather than silently
// falling through to EnsureDirs's empty-DataDir no-op and creating the notes
// database at a relative path in the process's current working directory.
func TestOpenJournal_ErrorsWhenDataDirEmpty(t *testing.T) {
	t.Chdir(t.TempDir())

	cfg := &config.Config{}
	if _, err := OpenJournal(cfg); err == nil {
		t.Fatal("expected an error when DataDir is empty")
	}
	if _, err := os.Stat(notes.DBPath("")); err == nil {
		t.Fatal("OpenJournal must not create a notes database in the working directory")
	}
}

// TestAssemble_RejectsUnknownToolsetNames guards against a regression where a
// misspelled or entirely nonexistent ADO_TOOLSETS entry was silently
// accepted: ToolsetEnabled simply never matched it, so it contributed zero
// tools with no diagnostic. Worse, a value that matches no known toolset at
// all (and isn't "all") makes AllToolsets report false, so *every* toolset -
// Azure DevOps, notes, and 7pace alike - is silently skipped and the server
// starts "successfully" exposing zero tools, which is indistinguishable from
// a working configuration until you count the tools. Assemble must instead
// fail fast with a clear error naming the bad entry.
func TestAssemble_RejectsUnknownToolsetNames(t *testing.T) {
	t.Run("misspelled entry among otherwise-valid ones", func(t *testing.T) {
		cfg := testConfig(t)
		cfg.Toolsets = []string{"cor", "wit"} // "cor" is a typo of "core"

		_, _, err := Assemble(cfg, "test-version")
		if err == nil {
			t.Fatal("expected Assemble to reject the misspelled toolset name \"cor\", got no error")
		}
		if !strings.Contains(err.Error(), "cor") {
			t.Errorf("error %q does not mention the unrecognized name %q", err.Error(), "cor")
		}
	})

	t.Run("entirely bogus entry disables the whole server silently otherwise", func(t *testing.T) {
		cfg := testConfig(t)
		cfg.Toolsets = []string{"bogus_nonexistent_toolset"}

		_, _, err := Assemble(cfg, "test-version")
		if err == nil {
			t.Fatal("expected Assemble to reject a wholly unrecognized ADO_TOOLSETS value, got no error (server would silently expose zero tools)")
		}
	})

	t.Run("valid names and \"all\" are accepted", func(t *testing.T) {
		cfg := testConfig(t)
		cfg.Toolsets = []string{"core", "wit", "notes", "sevenpace"}

		srv, cleanup, err := Assemble(cfg, "test-version")
		if err != nil {
			t.Fatalf("Assemble: %v", err)
		}
		defer cleanup()
		if srv == nil {
			t.Fatal("Assemble returned a nil server")
		}

		cfg2 := testConfig(t)
		cfg2.Toolsets = []string{"all"}
		_, cleanup2, err := Assemble(cfg2, "test-version")
		if err != nil {
			t.Fatalf("Assemble with toolsets=[\"all\"]: %v", err)
		}
		defer cleanup2()
	})
}

func TestOpenJournal_OpensSuccessfully(t *testing.T) {
	cfg := testConfig(t)

	store, err := OpenJournal(cfg)
	if err != nil {
		t.Fatalf("OpenJournal: %v", err)
	}
	if store == nil {
		t.Fatal("OpenJournal returned a nil store")
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Errorf("store.Close: %v", err)
		}
	}()
}
