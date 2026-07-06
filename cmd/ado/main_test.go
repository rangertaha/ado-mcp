// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/urfave/cli/v3"
)

// captureStdout redirects os.Stdout for the duration of f and returns
// everything written to it.
func captureStdout(t *testing.T, f func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w
	runErr := f()
	_ = w.Close()
	os.Stdout = old
	out, _ := io.ReadAll(r)
	return string(out), runErr
}

// --- parseID ---

func TestParseID(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    uint
		wantErr bool
	}{
		{"valid", "12", 12, false},
		{"zero", "0", 0, false},
		{"empty", "", 0, true},
		{"whitespace only", "   ", 0, true},
		{"non-numeric", "abc", 0, true},
		{"negative", "-5", 0, true},
		{"float", "1.5", 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseID(c.in)
			if c.wantErr {
				if err == nil {
					t.Fatalf("parseID(%q) = %d, nil; want error", c.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseID(%q) unexpected error: %v", c.in, err)
			}
			if got != c.want {
				t.Errorf("parseID(%q) = %d, want %d", c.in, got, c.want)
			}
		})
	}
}

// --- parseNoteTime ---

func TestParseNoteTime(t *testing.T) {
	if got, err := parseNoteTime(""); err != nil || got != nil {
		t.Errorf("parseNoteTime(\"\") = %v, %v; want nil, nil", got, err)
	}
	got, err := parseNoteTime("2026-06-29T09:00:00Z")
	if err != nil {
		t.Fatalf("parseNoteTime: %v", err)
	}
	if got == nil || got.Format("2006-01-02") != "2026-06-29" {
		t.Errorf("parseNoteTime = %v", got)
	}
	if _, err := parseNoteTime("not-a-time"); err == nil {
		t.Error("expected an error for an invalid time")
	}
}

// --- command structure ---

func TestNoteCommand_Structure(t *testing.T) {
	cmd := noteCommand()
	if cmd.Name != "note" {
		t.Errorf("Name = %q, want %q", cmd.Name, "note")
	}
	wantNames := map[string]bool{"add": false, "list": false, "update": false, "delete": false}
	for _, sub := range cmd.Commands {
		if _, ok := wantNames[sub.Name]; ok {
			wantNames[sub.Name] = true
		}
	}
	for name, found := range wantNames {
		if !found {
			t.Errorf("noteCommand() missing subcommand %q", name)
		}
	}
}

func TestNoteDeleteCommand_Structure(t *testing.T) {
	cmd := noteDeleteCommand()
	if cmd.Name != "delete" {
		t.Errorf("Name = %q, want %q", cmd.Name, "delete")
	}
	found := false
	for _, a := range cmd.Aliases {
		if a == "rm" {
			found = true
		}
	}
	if !found {
		t.Errorf("Aliases = %v, want to include %q", cmd.Aliases, "rm")
	}
	if cmd.Action == nil {
		t.Error("expected an Action")
	}
}

func flagNames(flags []cli.Flag) map[string]bool {
	names := map[string]bool{}
	for _, f := range flags {
		for _, n := range f.Names() {
			names[n] = true
		}
	}
	return names
}

func TestNoteAddCommand_Flags(t *testing.T) {
	cmd := noteAddCommand()
	if cmd.Name != "add" {
		t.Errorf("Name = %q, want %q", cmd.Name, "add")
	}
	names := flagNames(cmd.Flags)
	for _, want := range []string{"date", "start", "stop", "body", "project", "p", "env", "service", "version", "repo", "branch", "users"} {
		if !names[want] {
			t.Errorf("noteAddCommand() flags = %v, missing %q", names, want)
		}
	}
}

func TestNoteListCommand_Flags(t *testing.T) {
	cmd := noteListCommand()
	if cmd.Name != "list" {
		t.Errorf("Name = %q, want %q", cmd.Name, "list")
	}
	names := flagNames(cmd.Flags)
	for _, want := range []string{"date", "from", "to", "project", "env", "service", "version", "repo", "branch", "user", "search", "limit"} {
		if !names[want] {
			t.Errorf("noteListCommand() flags = %v, missing %q", names, want)
		}
	}
}

func TestNoteUpdateCommand_Flags(t *testing.T) {
	cmd := noteUpdateCommand()
	if cmd.Name != "update" {
		t.Errorf("Name = %q, want %q", cmd.Name, "update")
	}
	names := flagNames(cmd.Flags)
	for _, want := range []string{"summary", "s", "date", "start", "stop", "body", "project", "env", "service", "version", "repo", "branch", "users"} {
		if !names[want] {
			t.Errorf("noteUpdateCommand() flags = %v, missing %q", names, want)
		}
	}
}

// runMCP wires signal.NotifyContext(ctx, SIGINT, SIGTERM) around the served
// context specifically so an MCP client/host stopping the stdio subprocess
// (its normal, expected shutdown path) cancels it. That cancellation must be
// treated as a clean shutdown, not surfaced as a fatal error: cmd/ado's
// main() prints any non-nil error from the command tree to stderr and calls
// os.Exit(1), which would make every ordinary shutdown look like a crash to
// process supervisors and MCP hosts checking the exit code.
func TestRunMCP_ExitsCleanlyOnContextCancellation(t *testing.T) {
	t.Setenv("ADO_ORG_URL", "https://dev.azure.com/faketestorg")
	t.Setenv("ADO_PAT", "faketoken")
	t.Setenv("ADO_MCP_HOME", t.TempDir())

	// Give the server a stdin it will never receive input on, so it just
	// waits for a request the way it would with an idle MCP client.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	defer func() { _ = w.Close() }()
	oldStdin := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = oldStdin }()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- runMCP(ctx, nil) }()

	// Let the server finish starting up, then cancel: this is exactly what
	// SIGINT/SIGTERM does via signal.NotifyContext inside runMCP.
	time.Sleep(100 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Errorf("runMCP() after context cancellation = %v, want nil (a signal-triggered shutdown must not be reported as an error)", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runMCP did not return after context cancellation")
	}
}

func TestMcpCommand_Structure(t *testing.T) {
	cmd := mcpCommand()
	if cmd.Name != "mcp" {
		t.Errorf("Name = %q, want %q", cmd.Name, "mcp")
	}
	if cmd.Action == nil {
		t.Error("expected an Action")
	}
}

func TestTestCommand_Structure(t *testing.T) {
	cmd := testCommand()
	if cmd.Name != "test" {
		t.Errorf("Name = %q, want %q", cmd.Name, "test")
	}
	if cmd.Action == nil {
		t.Error("expected an Action")
	}
}

// --- openStore ---

func TestOpenStore(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	store, closeStore, err := openStore()
	if err != nil {
		t.Fatalf("openStore: %v", err)
	}
	defer closeStore()
	if store == nil {
		t.Fatal("expected a non-nil store")
	}
}

// openStore must load .env the same way runMCP/testCommand do, so `ado note`
// shares the same data directory as `ado mcp` when ADO_MCP_HOME is set only
// in a .env file (per the documented local-development workflow) rather than
// exported into the shell — otherwise the CLI and the MCP server silently
// split their notes across two different SQLite files.
func TestOpenStore_LoadsADOMCPHomeFromDotEnv(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", "") // not set in the shell; must come from .env
	cwd := t.TempDir()
	t.Chdir(cwd)

	envHome := filepath.Join(cwd, "custom-home")
	if err := os.WriteFile(".env", []byte("ADO_MCP_HOME="+envHome+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	store, closeStore, err := openStore()
	if err != nil {
		t.Fatalf("openStore: %v", err)
	}
	defer closeStore()
	if store == nil {
		t.Fatal("expected a non-nil store")
	}

	if _, err := os.Stat(filepath.Join(envHome, "data", "ado-mcp.db")); err != nil {
		t.Errorf("expected the notes db under %s (from .env ADO_MCP_HOME), got: %v", envHome, err)
	}
}

// --- end-to-end CLI behavior, backed by a temp-dir store ---

func newNoteRoot() *cli.Command {
	return &cli.Command{
		Name:           "ado",
		Commands:       []*cli.Command{noteCommand()},
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
	}
}

func TestNoteAddListUpdateDelete_EndToEnd(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	ctx := context.Background()

	// add
	out, err := captureStdout(t, func() error {
		return newNoteRoot().Run(ctx, []string{"ado", "note", "add", "--project", "Core", "did", "the", "thing"})
	})
	if err != nil {
		t.Fatalf("note add: %v", err)
	}
	if !strings.Contains(out, "added #") || !strings.Contains(out, "did the thing") {
		t.Errorf("note add output = %q", out)
	}
	// Extract the assigned ID, e.g. "added #1  2026-...".
	idField := strings.TrimPrefix(strings.Fields(out)[1], "#")

	// list: should show the entry.
	out, err = captureStdout(t, func() error {
		return newNoteRoot().Run(ctx, []string{"ado", "note", "list"})
	})
	if err != nil {
		t.Fatalf("note list: %v", err)
	}
	if !strings.Contains(out, "did the thing") || !strings.Contains(out, "Core") {
		t.Errorf("note list output = %q", out)
	}

	// update
	out, err = captureStdout(t, func() error {
		return newNoteRoot().Run(ctx, []string{"ado", "note", "update", idField, "--summary", "revised summary", "--env", "prod"})
	})
	if err != nil {
		t.Fatalf("note update: %v", err)
	}
	if !strings.Contains(out, "updated #"+idField) || !strings.Contains(out, "revised summary") {
		t.Errorf("note update output = %q", out)
	}

	// list again: should reflect the update.
	out, err = captureStdout(t, func() error {
		return newNoteRoot().Run(ctx, []string{"ado", "note", "list"})
	})
	if err != nil {
		t.Fatalf("note list (after update): %v", err)
	}
	if !strings.Contains(out, "revised summary") {
		t.Errorf("note list output after update = %q", out)
	}

	// delete
	out, err = captureStdout(t, func() error {
		return newNoteRoot().Run(ctx, []string{"ado", "note", "delete", idField})
	})
	if err != nil {
		t.Fatalf("note delete: %v", err)
	}
	if !strings.Contains(out, "deleted #"+idField) {
		t.Errorf("note delete output = %q", out)
	}

	// list once more: should be empty.
	out, err = captureStdout(t, func() error {
		return newNoteRoot().Run(ctx, []string{"ado", "note", "list"})
	})
	if err != nil {
		t.Fatalf("note list (after delete): %v", err)
	}
	if !strings.Contains(out, "no notes") {
		t.Errorf("note list output after delete = %q", out)
	}
}

func TestNoteAddCommand_RequiresSummary(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	err := newNoteRoot().Run(context.Background(), []string{"ado", "note", "add"})
	if err == nil {
		t.Fatal("expected an error when no summary is given")
	}
}

func TestNoteAddCommand_InvalidStart(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	err := newNoteRoot().Run(context.Background(), []string{"ado", "note", "add", "--start", "not-a-time", "something"})
	if err == nil {
		t.Fatal("expected an error for an invalid --start value")
	}
}

func TestNoteUpdateCommand_RequiresID(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	err := newNoteRoot().Run(context.Background(), []string{"ado", "note", "update"})
	if err == nil {
		t.Fatal("expected an error when no ID is given")
	}
}

func TestNoteUpdateCommand_RequiresAtLeastOneField(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	ctx := context.Background()
	out, err := captureStdout(t, func() error {
		return newNoteRoot().Run(ctx, []string{"ado", "note", "add", "something"})
	})
	if err != nil {
		t.Fatalf("note add: %v", err)
	}
	idField := strings.TrimPrefix(strings.Fields(out)[1], "#")

	err = newNoteRoot().Run(ctx, []string{"ado", "note", "update", idField})
	if err == nil {
		t.Fatal("expected an error when no field flags are given")
	}
}

func TestNoteDeleteCommand_RequiresID(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	err := newNoteRoot().Run(context.Background(), []string{"ado", "note", "delete"})
	if err == nil {
		t.Fatal("expected an error when no ID is given")
	}
}

func TestNoteUpdateCommand_InvalidID(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	err := newNoteRoot().Run(context.Background(), []string{"ado", "note", "update", "notanumber", "--summary", "x"})
	if err == nil {
		t.Fatal("expected an error for a non-numeric ID")
	}
}
