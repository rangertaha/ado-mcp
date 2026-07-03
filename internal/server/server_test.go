// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type inT struct {
	X string `json:"x" jsonschema:"a value"`
}
type outT struct {
	Y string `json:"y" jsonschema:"a result"`
}

func handler(context.Context, *mcp.CallToolRequest, inT) (*mcp.CallToolResult, outT, error) {
	return nil, outT{}, nil
}

func TestRegister_ReadOnlySuppressesWriteTools(t *testing.T) {
	s := New("test", "v0", true) // read-only

	Register(s, ToolDef{Name: "read_tool"}, handler)
	Register(s, ToolDef{Name: "write_tool", Write: true}, handler)

	if got := s.ToolCount(); got != 1 {
		t.Fatalf("ToolCount = %d, want 1 (write tool suppressed)", got)
	}
}

func TestRegister_ReadWriteRegistersBoth(t *testing.T) {
	s := New("test", "v0", false)

	Register(s, ToolDef{Name: "read_tool"}, handler)
	Register(s, ToolDef{Name: "write_tool", Write: true}, handler)

	if got := s.ToolCount(); got != 2 {
		t.Fatalf("ToolCount = %d, want 2", got)
	}
}

func TestNoteToolset(t *testing.T) {
	s := New("test", "v0", false)
	s.NoteToolset("core")
	s.NoteToolset("wit")
	got := s.Toolsets()
	if len(got) != 2 || got[0] != "core" || got[1] != "wit" {
		t.Errorf("Toolsets = %v, want [core wit]", got)
	}
}

func TestList(t *testing.T) {
	lr := List([]int{1, 2, 3})
	if lr.Count != 3 || len(lr.Items) != 3 {
		t.Errorf("List() = %+v, want count 3", lr)
	}
}

func TestPagedList(t *testing.T) {
	pr := PagedList([]int{1, 2, 3}, "next-token")
	if pr.Count != 3 || len(pr.Items) != 3 || pr.ContinuationToken != "next-token" {
		t.Errorf("PagedList() = %+v, want count 3 and token %q", pr, "next-token")
	}
	empty := PagedList([]int{}, "")
	if empty.Count != 0 || empty.ContinuationToken != "" {
		t.Errorf("PagedList() with no token = %+v, want empty token", empty)
	}
}

func TestReadOnly(t *testing.T) {
	if s := New("test", "v0", true); !s.ReadOnly() {
		t.Error("ReadOnly() = false, want true")
	}
	if s := New("test", "v0", false); s.ReadOnly() {
		t.Error("ReadOnly() = true, want false")
	}
}

func TestPromptCount_StartsAtZero(t *testing.T) {
	s := New("test", "v0", false)
	if got := s.PromptCount(); got != 0 {
		t.Errorf("PromptCount() = %d, want 0", got)
	}
}

func TestAddPrompt_IncrementsPromptCount(t *testing.T) {
	s := New("test", "v0", false)
	render := func(map[string]string) string { return "hi" }

	s.AddPrompt("greet", "greets someone", []PromptArg{{Name: "name", Description: "who to greet", Required: true}}, render)
	if got := s.PromptCount(); got != 1 {
		t.Fatalf("PromptCount() = %d, want 1", got)
	}

	s.AddPrompt("farewell", "says bye", nil, render)
	if got := s.PromptCount(); got != 2 {
		t.Fatalf("PromptCount() = %d, want 2", got)
	}
}

// connectClient wires an in-memory client/server pair to s and returns the
// connected client session plus a cleanup func. It exercises Connect end to
// end, the same pattern used by cmd/test's live integration sweep.
func connectClient(t *testing.T, ctx context.Context, s *Server) (*mcp.ClientSession, *mcp.ServerSession, func()) {
	t.Helper()
	clientT, serverT := mcp.NewInMemoryTransports()

	ss, err := s.Connect(ctx, serverT)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}

	c := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "v0"}, nil)
	cs, err := c.Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	return cs, ss, func() { _ = cs.Close(); _ = ss.Close() }
}

func TestConnect_ServesRegisteredPrompt(t *testing.T) {
	s := New("test", "v0", false)
	s.AddPrompt("greet", "greets someone", []PromptArg{{Name: "name", Description: "who to greet", Required: true}},
		func(args map[string]string) string { return "Hello, " + args["name"] })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cs, _, cleanup := connectClient(t, ctx, s)
	defer cleanup()

	res, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "greet", Arguments: map[string]string{"name": "world"}})
	if err != nil {
		t.Fatalf("GetPrompt: %v", err)
	}
	if len(res.Messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(res.Messages))
	}
	tc, ok := res.Messages[0].Content.(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected TextContent, got %T", res.Messages[0].Content)
	}
	if tc.Text != "Hello, world" {
		t.Errorf("prompt text = %q, want %q", tc.Text, "Hello, world")
	}
}

func TestConnect_ReturnsWorkingSession(t *testing.T) {
	s := New("test", "v0", false)
	Register(s, ToolDef{Name: "read_tool"}, handler)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cs, _, cleanup := connectClient(t, ctx, s)
	defer cleanup()

	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools.Tools) != 1 || tools.Tools[0].Name != "read_tool" {
		t.Errorf("ListTools = %+v, want [read_tool]", tools.Tools)
	}
}

func TestRun_ReturnsContextErrorOnCancel(t *testing.T) {
	s := New("test", "v0", false)
	_, serverT := mcp.NewInMemoryTransports()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- s.Run(ctx, serverT) }()

	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Run() error = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after context cancellation")
	}
}
