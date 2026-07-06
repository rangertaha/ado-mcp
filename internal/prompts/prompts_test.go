// SPDX-License-Identifier: MIT

package prompts

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rangertaha/ado-mcp/internal/server"
)

func TestRegister_AddsPrompts(t *testing.T) {
	s := server.New("test", "v0", false)

	if got := s.PromptCount(); got != 0 {
		t.Fatalf("PromptCount before Register = %d, want 0", got)
	}

	Register(s)

	if got := s.PromptCount(); got == 0 {
		t.Fatal("PromptCount after Register = 0, want > 0")
	}
}

// getPromptText connects to srv over an in-memory transport, requests the
// named prompt with the given arguments, and returns its rendered text.
func getPromptText(t *testing.T, srv *server.Server, name string, args map[string]string) string {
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

	result, err := clientSession.GetPrompt(ctx, &mcp.GetPromptParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("GetPrompt(%q): %v", name, err)
	}
	if len(result.Messages) != 1 {
		t.Fatalf("GetPrompt(%q) returned %d messages, want 1", name, len(result.Messages))
	}
	text, ok := result.Messages[0].Content.(*mcp.TextContent)
	if !ok {
		t.Fatalf("GetPrompt(%q) message content is %T, want *mcp.TextContent", name, result.Messages[0].Content)
	}
	return text.Text
}

// TestPrompts_RenderSubstitutesArguments exercises every registered prompt's
// render function (not just its registration), including both branches of
// each prompt whose steps vary based on an optional argument.
func TestPrompts_RenderSubstitutesArguments(t *testing.T) {
	srv := server.New("test", "v0", false)
	Register(srv)

	if text := getPromptText(t, srv, "triage_bug", map[string]string{"project": "Proj", "id": "42"}); !strings.Contains(text, `work item 42 in project "Proj"`) {
		t.Errorf("triage_bug: missing substituted args: %s", text)
	}

	if text := getPromptText(t, srv, "review_pr", map[string]string{"project": "Proj", "repo": "myrepo", "pullRequestId": "7"}); !strings.Contains(text, `pull request 7 in repo "myrepo" (project "Proj")`) {
		t.Errorf("review_pr: missing substituted args: %s", text)
	}

	if text := getPromptText(t, srv, "sprint_status", map[string]string{"project": "Proj", "team": "Alpha"}); !strings.Contains(text, `team "Alpha" in project "Proj"`) {
		t.Errorf("sprint_status: missing substituted args: %s", text)
	}

	if text := getPromptText(t, srv, "explore_repo", map[string]string{"project": "Proj", "repo": "myrepo"}); !strings.Contains(text, `repository "myrepo" in project "Proj"`) {
		t.Errorf("explore_repo: missing substituted args: %s", text)
	}

	t.Run("update_wiki_page", func(t *testing.T) {
		args := map[string]string{"project": "Proj", "wiki": "Proj.wiki", "path": "/Home"}

		withoutTopic := getPromptText(t, srv, "update_wiki_page", args)
		if !strings.Contains(withoutTopic, "Ask me for the content") {
			t.Errorf("no topic: expected the ask-for-content step, got: %s", withoutTopic)
		}

		withTopic := getPromptText(t, srv, "update_wiki_page", map[string]string{"project": "Proj", "wiki": "Proj.wiki", "path": "/Home", "topic": "onboarding"}) //nolint:lll
		if !strings.Contains(withTopic, "Draft Markdown content for the page about: onboarding") {
			t.Errorf("with topic: expected the draft-content step, got: %s", withTopic)
		}
	})

	t.Run("new_note", func(t *testing.T) {
		withoutSummary := getPromptText(t, srv, "new_note", nil)
		if !strings.Contains(withoutSummary, "Ask me for a short summary") {
			t.Errorf("no summary: expected the ask-for-summary step, got: %s", withoutSummary)
		}

		withSummary := getPromptText(t, srv, "new_note", map[string]string{"summary": "fixed the build"})
		if !strings.Contains(withSummary, `Use "fixed the build" as the summary`) {
			t.Errorf("with summary: expected the summary substitution, got: %s", withSummary)
		}
	})

	t.Run("log_my_day", func(t *testing.T) {
		defaults := getPromptText(t, srv, "log_my_day", nil)
		if !strings.Contains(defaults, "Help me log time in 7pace for today.") {
			t.Errorf("no args: expected default date 'today', got: %s", defaults)
		}
		if !strings.Contains(defaults, "Ask me how long I spent on each.") {
			t.Errorf("no args: expected the ask-per-item step, got: %s", defaults)
		}

		withArgs := getPromptText(t, srv, "log_my_day", map[string]string{"date": "2026-06-28", "totalHours": "8"})
		if !strings.Contains(withArgs, "Help me log time in 7pace for 2026-06-28.") {
			t.Errorf("with args: expected the given date, got: %s", withArgs)
		}
		if !strings.Contains(withArgs, "Distribute 8 hours across them") {
			t.Errorf("with args: expected the distribute-hours step, got: %s", withArgs)
		}
	})
}
