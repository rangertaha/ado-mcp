// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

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

// --- dash ---

func TestDash(t *testing.T) {
	if got := dash(true, "T"); got != "T" {
		t.Errorf("dash(true, %q) = %q, want %q", "T", got, "T")
	}
	if got := dash(false, "T"); got != "-" {
		t.Errorf("dash(false, %q) = %q, want %q", "T", got, "-")
	}
}

// --- command structure ---

func TestLogCommand_Structure(t *testing.T) {
	cmd := logCommand()
	if cmd.Name != "log" {
		t.Errorf("Name = %q, want %q", cmd.Name, "log")
	}
	wantNames := map[string]bool{"add": false, "list": false, "update": false, "delete": false}
	for _, sub := range cmd.Commands {
		if _, ok := wantNames[sub.Name]; ok {
			wantNames[sub.Name] = true
		}
	}
	for name, found := range wantNames {
		if !found {
			t.Errorf("logCommand() missing subcommand %q", name)
		}
	}
}

func TestLogDeleteCommand_Structure(t *testing.T) {
	cmd := logDeleteCommand()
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

func TestLogAddCommand_Flags(t *testing.T) {
	cmd := logAddCommand()
	if cmd.Name != "add" {
		t.Errorf("Name = %q, want %q", cmd.Name, "add")
	}
	names := flagNames(cmd.Flags)
	for _, want := range []string{"date", "minutes", "m", "project", "p", "work-item", "w", "activity", "a", "tags"} {
		if !names[want] {
			t.Errorf("logAddCommand() flags = %v, missing %q", names, want)
		}
	}
}

func TestLogListCommand_Flags(t *testing.T) {
	cmd := logListCommand()
	if cmd.Name != "list" {
		t.Errorf("Name = %q, want %q", cmd.Name, "list")
	}
	names := flagNames(cmd.Flags)
	for _, want := range []string{"date", "from", "to", "limit", "unlogged"} {
		if !names[want] {
			t.Errorf("logListCommand() flags = %v, missing %q", names, want)
		}
	}
}

func TestLogUpdateCommand_Flags(t *testing.T) {
	cmd := logUpdateCommand()
	if cmd.Name != "update" {
		t.Errorf("Name = %q, want %q", cmd.Name, "update")
	}
	names := flagNames(cmd.Flags)
	for _, want := range []string{"summary", "s", "date", "minutes", "m", "project", "p", "work-item", "w", "activity", "a", "tags", "ticket-created", "hours-logged"} {
		if !names[want] {
			t.Errorf("logUpdateCommand() flags = %v, missing %q", names, want)
		}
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

// --- end-to-end CLI behavior, backed by a temp-dir journal ---

func newLogRoot() *cli.Command {
	return &cli.Command{
		Name:           "ado",
		Commands:       []*cli.Command{logCommand()},
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
	}
}

func TestLogAddListUpdateDelete_EndToEnd(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	ctx := context.Background()

	// add
	out, err := captureStdout(t, func() error {
		return newLogRoot().Run(ctx, []string{"ado", "log", "add", "--minutes", "30", "--project", "Core", "did", "the", "thing"})
	})
	if err != nil {
		t.Fatalf("log add: %v", err)
	}
	if !strings.Contains(out, "added #") || !strings.Contains(out, "did the thing") {
		t.Errorf("log add output = %q", out)
	}
	// Extract the assigned ID, e.g. "added #1  2026-...".
	idField := strings.TrimPrefix(strings.Fields(out)[1], "#")

	// list: should show the entry.
	out, err = captureStdout(t, func() error {
		return newLogRoot().Run(ctx, []string{"ado", "log", "list"})
	})
	if err != nil {
		t.Fatalf("log list: %v", err)
	}
	if !strings.Contains(out, "did the thing") || !strings.Contains(out, "Core") {
		t.Errorf("log list output = %q", out)
	}

	// update
	out, err = captureStdout(t, func() error {
		return newLogRoot().Run(ctx, []string{"ado", "log", "update", idField, "--summary", "revised summary", "--hours-logged"})
	})
	if err != nil {
		t.Fatalf("log update: %v", err)
	}
	if !strings.Contains(out, "updated #"+idField) || !strings.Contains(out, "revised summary") {
		t.Errorf("log update output = %q", out)
	}

	// list again: should reflect the update.
	out, err = captureStdout(t, func() error {
		return newLogRoot().Run(ctx, []string{"ado", "log", "list"})
	})
	if err != nil {
		t.Fatalf("log list (after update): %v", err)
	}
	if !strings.Contains(out, "revised summary") {
		t.Errorf("log list output after update = %q", out)
	}

	// delete
	out, err = captureStdout(t, func() error {
		return newLogRoot().Run(ctx, []string{"ado", "log", "delete", idField})
	})
	if err != nil {
		t.Fatalf("log delete: %v", err)
	}
	if !strings.Contains(out, "deleted #"+idField) {
		t.Errorf("log delete output = %q", out)
	}

	// list once more: should be empty.
	out, err = captureStdout(t, func() error {
		return newLogRoot().Run(ctx, []string{"ado", "log", "list"})
	})
	if err != nil {
		t.Fatalf("log list (after delete): %v", err)
	}
	if !strings.Contains(out, "no entries") {
		t.Errorf("log list output after delete = %q", out)
	}
}

func TestLogAddCommand_RequiresSummary(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	err := newLogRoot().Run(context.Background(), []string{"ado", "log", "add"})
	if err == nil {
		t.Fatal("expected an error when no summary is given")
	}
}

func TestLogUpdateCommand_RequiresID(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	err := newLogRoot().Run(context.Background(), []string{"ado", "log", "update"})
	if err == nil {
		t.Fatal("expected an error when no ID is given")
	}
}

func TestLogUpdateCommand_RequiresAtLeastOneField(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	ctx := context.Background()
	out, err := captureStdout(t, func() error {
		return newLogRoot().Run(ctx, []string{"ado", "log", "add", "something"})
	})
	if err != nil {
		t.Fatalf("log add: %v", err)
	}
	idField := strings.TrimPrefix(strings.Fields(out)[1], "#")

	err = newLogRoot().Run(ctx, []string{"ado", "log", "update", idField})
	if err == nil {
		t.Fatal("expected an error when no field flags are given")
	}
}

func TestLogDeleteCommand_RequiresID(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	err := newLogRoot().Run(context.Background(), []string{"ado", "log", "delete"})
	if err == nil {
		t.Fatal("expected an error when no ID is given")
	}
}

func TestLogUpdateCommand_InvalidID(t *testing.T) {
	t.Setenv("ADO_MCP_HOME", t.TempDir())
	err := newLogRoot().Run(context.Background(), []string{"ado", "log", "update", "notanumber", "--summary", "x"})
	if err == nil {
		t.Fatal("expected an error for a non-numeric ID")
	}
}
