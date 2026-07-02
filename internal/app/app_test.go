// SPDX-License-Identifier: MIT

package app

import (
	"path/filepath"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/config"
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
