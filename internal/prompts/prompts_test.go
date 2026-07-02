// SPDX-License-Identifier: MIT

package prompts

import (
	"testing"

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
