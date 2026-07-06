// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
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

// runMCP treats a closed stdin (EOF on the stdio transport) the same as any
// other clean transport shutdown, distinct from the SIGINT/SIGTERM path
// covered by TestRunMCP_ExitsCleanlyOnContextCancellation: here the context
// is never canceled at all, so srv.Run must return nil on its own.
func TestRunMCP_ExitsCleanlyOnStdinEOF(t *testing.T) {
	t.Setenv("ADO_ORG_URL", "https://dev.azure.com/faketestorg")
	t.Setenv("ADO_PAT", "faketoken")
	t.Setenv("ADO_MCP_HOME", t.TempDir())

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	oldStdin := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = oldStdin }()

	errCh := make(chan error, 1)
	go func() { errCh <- runMCP(context.Background(), nil) }()

	time.Sleep(100 * time.Millisecond)
	_ = w.Close() // EOF on stdin, as if the MCP client/host closed the pipe

	select {
	case err := <-errCh:
		if err != nil {
			t.Errorf("runMCP() after stdin EOF = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runMCP did not return after stdin EOF")
	}
}

func TestRunMCP_ReturnsConfigError(t *testing.T) {
	t.Chdir(t.TempDir()) // no ambient .env to interfere
	t.Setenv("ADO_ORG_URL", "")
	t.Setenv("ADO_PAT", "")

	err := runMCP(context.Background(), nil)
	if err == nil {
		t.Fatal("expected a configuration error when ADO_ORG_URL/ADO_PAT are unset")
	}
	if !strings.Contains(err.Error(), "configuration error") {
		t.Errorf("err = %v, want it to mention a configuration error", err)
	}
}

// A misspelled or nonexistent ADO_TOOLSETS entry fails app.Assemble, which
// runMCP must surface directly (the branch below the config.Load check).
func TestRunMCP_ReturnsAssembleError(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("ADO_ORG_URL", "https://dev.azure.com/faketestorg")
	t.Setenv("ADO_PAT", "faketoken")
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	t.Setenv("ADO_TOOLSETS", "bogus_nonexistent_toolset")

	err := runMCP(context.Background(), nil)
	if err == nil {
		t.Fatal("expected an error from app.Assemble for an unrecognized toolset")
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

func TestTestCommand_ReturnsConfigError(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("ADO_ORG_URL", "")
	t.Setenv("ADO_PAT", "")

	err := testCommand().Run(context.Background(), []string{"ado", "test"})
	if err == nil {
		t.Fatal("expected a configuration error when ADO_ORG_URL/ADO_PAT are unset")
	}
	if !strings.Contains(err.Error(), "configuration error") {
		t.Errorf("err = %v, want it to mention a configuration error", err)
	}
}

func TestTestCommand_ReturnsConnectionError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	t.Chdir(t.TempDir())
	t.Setenv("ADO_ORG_URL", srv.URL)
	t.Setenv("ADO_PAT", "faketoken")

	err := testCommand().Run(context.Background(), []string{"ado", "test"})
	if err == nil {
		t.Fatal("expected an error when the profile check fails")
	}
	if !strings.Contains(err.Error(), "connecting to") {
		t.Errorf("err = %v, want it to mention connecting to the org", err)
	}
}

func TestTestCommand_SucceedsAndPrintsIdentity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":           "u1",
			"displayName":  "Ada Lovelace",
			"emailAddress": "ada@example.com",
		})
	}))
	defer srv.Close()

	t.Chdir(t.TempDir())
	t.Setenv("ADO_ORG_URL", srv.URL)
	t.Setenv("ADO_PAT", "faketoken")

	out, err := captureStdout(t, func() error {
		return testCommand().Run(context.Background(), []string{"ado", "test"})
	})
	if err != nil {
		t.Fatalf("test command: %v", err)
	}
	if !strings.Contains(out, "OK  connected to "+srv.URL) {
		t.Errorf("output = %q, missing connected-to line", out)
	}
	if !strings.Contains(out, "Ada Lovelace <ada@example.com>") {
		t.Errorf("output = %q, missing identity with email", out)
	}
}

// A profile with no email address exercises the other branch of the
// "who" formatting (display name alone, no angle-bracketed address).
func TestTestCommand_SucceedsWithoutEmail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":          "u1",
			"displayName": "Service Account",
		})
	}))
	defer srv.Close()

	t.Chdir(t.TempDir())
	t.Setenv("ADO_ORG_URL", srv.URL)
	t.Setenv("ADO_PAT", "faketoken")

	out, err := captureStdout(t, func() error {
		return testCommand().Run(context.Background(), []string{"ado", "test"})
	})
	if err != nil {
		t.Fatalf("test command: %v", err)
	}
	if !strings.Contains(out, "authenticated as Service Account\n") {
		t.Errorf("output = %q, want the bare display name with no email", out)
	}
}

// main() itself calls os.Exit on error, so it can't be exercised in-process;
// this re-invokes the test binary as a subprocess that calls main() directly,
// covering both the error (exit 1) and success (exit 0) branches.
// subprocessArgSep joins/splits multi-word program args through the
// ADO_MAIN_SUBPROCESS_ARGS environment variable (an ASCII unit separator,
// unlikely to collide with real argument text).
const subprocessArgSep = "\x1f"

func TestMain_SubprocessBehavior(t *testing.T) {
	if argsCSV := os.Getenv("ADO_MAIN_SUBPROCESS_ARGS"); argsCSV != "" {
		// Rebuild os.Args as main() would see it for a real invocation:
		// argv[0] plus the subcommand/flags under test.
		os.Args = append([]string{os.Args[0]}, strings.Split(argsCSV, subprocessArgSep)...)
		main()
		return
	}

	t.Run("unknown subcommand exits 1 and prints to stderr", func(t *testing.T) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestMain_SubprocessBehavior$")
		cmd.Env = append(os.Environ(), "ADO_MAIN_SUBPROCESS_ARGS=bogus-subcommand")
		out, err := cmd.CombinedOutput()

		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("expected the subprocess to exit non-zero, got err=%v, output=%s", err, out)
		}
		if exitErr.ExitCode() != 1 {
			t.Errorf("exit code = %d, want 1; output=%s", exitErr.ExitCode(), out)
		}
		if !strings.Contains(string(out), "ado: ") {
			t.Errorf("expected stderr prefixed with %q, got: %s", "ado: ", out)
		}
	})

	t.Run("successful subcommand exits 0", func(t *testing.T) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestMain_SubprocessBehavior$")
		cmd.Env = append(os.Environ(),
			"ADO_MAIN_SUBPROCESS_ARGS=note"+subprocessArgSep+"list",
			"ADO_MCP_HOME="+t.TempDir())
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("expected a clean exit, got err=%v, output=%s", err, out)
		}
		if !strings.Contains(string(out), "no notes") {
			t.Errorf("output = %s", out)
		}
	})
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

// brokenDataDirHome returns an ADO_MCP_HOME whose "data" subdirectory can
// never be created (a regular file already occupies that path), so any
// openStore() call underneath it fails deterministically at
// app.OpenJournal/EnsureDirs's os.MkdirAll.
func brokenDataDirHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "data"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestNoteAddCommand_InvalidStop(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	err := newNoteRoot().Run(context.Background(), []string{"ado", "note", "add", "--stop", "not-a-time", "something"})
	if err == nil {
		t.Fatal("expected an error for an invalid --stop value")
	}
}

func TestNoteAddCommand_OpenStoreFailure(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", brokenDataDirHome(t))
	err := newNoteRoot().Run(context.Background(), []string{"ado", "note", "add", "something"})
	if err == nil {
		t.Fatal("expected an error when the notes store cannot be opened")
	}
}

func TestNoteListCommand_OpenStoreFailure(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", brokenDataDirHome(t))
	err := newNoteRoot().Run(context.Background(), []string{"ado", "note", "list"})
	if err == nil {
		t.Fatal("expected an error when the notes store cannot be opened")
	}
}

// A note added without --project must print "-" as its project column
// placeholder, the other branch of noteListCommand's empty-project check.
func TestNoteListCommand_ShowsDashForEmptyProject(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	ctx := context.Background()

	if _, err := captureStdout(t, func() error {
		return newNoteRoot().Run(ctx, []string{"ado", "note", "add", "noprojectnote"})
	}); err != nil {
		t.Fatalf("note add: %v", err)
	}

	out, err := captureStdout(t, func() error {
		return newNoteRoot().Run(ctx, []string{"ado", "note", "list"})
	})
	if err != nil {
		t.Fatalf("note list: %v", err)
	}
	fields := strings.Fields(out)
	if len(fields) < 3 || fields[2] != "-" {
		t.Errorf("expected %q as the project placeholder, got fields=%v (output=%q)", "-", fields, out)
	}
}

func TestNoteUpdateCommand_OpenStoreFailure(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", brokenDataDirHome(t))
	err := newNoteRoot().Run(context.Background(), []string{"ado", "note", "update", "1", "--summary", "x"})
	if err == nil {
		t.Fatal("expected an error when the notes store cannot be opened")
	}
}

func TestNoteUpdateCommand_NonexistentID(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	err := newNoteRoot().Run(context.Background(), []string{"ado", "note", "update", "9999", "--summary", "x"})
	if err == nil {
		t.Fatal("expected an error updating a note ID that doesn't exist")
	}
}

func addNote(t *testing.T, ctx context.Context, args ...string) string {
	t.Helper()
	out, err := captureStdout(t, func() error {
		return newNoteRoot().Run(ctx, append([]string{"ado", "note", "add"}, args...))
	})
	if err != nil {
		t.Fatalf("note add: %v", err)
	}
	return strings.TrimPrefix(strings.Fields(out)[1], "#")
}

func TestNoteUpdateCommand_InvalidStart(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	ctx := context.Background()
	id := addNote(t, ctx, "something")

	if err := newNoteRoot().Run(ctx, []string{"ado", "note", "update", id, "--start", "not-a-time"}); err == nil {
		t.Fatal("expected an error for an invalid --start value")
	}
}

func TestNoteUpdateCommand_InvalidStop(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	ctx := context.Background()
	id := addNote(t, ctx, "something")

	if err := newNoteRoot().Run(ctx, []string{"ado", "note", "update", id, "--stop", "not-a-time"}); err == nil {
		t.Fatal("expected an error for an invalid --stop value")
	}
}

// Exercises every optional field flag on `note update` in one call, covering
// each cmd.IsSet(...) branch's true side (the false side is already covered
// by the other update tests, which each set only a subset of flags).
func TestNoteUpdateCommand_AllFields(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	ctx := context.Background()
	id := addNote(t, ctx, "original")

	out, err := captureStdout(t, func() error {
		return newNoteRoot().Run(ctx, []string{
			"ado", "note", "update", id,
			"--summary", "revised",
			"--date", "2026-01-02",
			"--start", "2026-01-02T09:00:00Z",
			"--stop", "2026-01-02T17:00:00Z",
			"--body", "full body",
			"--project", "Proj",
			"--env", "prod",
			"--service", "svc",
			"--version", "1.2.3",
			"--repo", "repo",
			"--branch", "main",
			"--users", "alice,bob",
		})
	})
	if err != nil {
		t.Fatalf("note update: %v", err)
	}
	if !strings.Contains(out, "updated #"+id) || !strings.Contains(out, "revised") {
		t.Errorf("note update output = %q", out)
	}
}

func TestNoteDeleteCommand_OpenStoreFailure(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", brokenDataDirHome(t))
	err := newNoteRoot().Run(context.Background(), []string{"ado", "note", "delete", "1"})
	if err == nil {
		t.Fatal("expected an error when the notes store cannot be opened")
	}
}

func TestNoteDeleteCommand_NonexistentID(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	err := newNoteRoot().Run(context.Background(), []string{"ado", "note", "delete", "9999"})
	if err == nil {
		t.Fatal("expected an error deleting a note ID that doesn't exist")
	}
}
