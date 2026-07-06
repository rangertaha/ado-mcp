// SPDX-License-Identifier: MIT

// Package app assembles the fully-configured ado-mcp server from configuration.
// It is shared by the command entry point (cmd/ado) and the integration
// tests (cmd/test), so the exact server the binary runs is the one under test.
package app

import (
	"errors"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/ado/advsec"
	"github.com/rangertaha/ado-mcp/internal/ado/approvals"
	"github.com/rangertaha/ado-mcp/internal/ado/artifacts"
	"github.com/rangertaha/ado-mcp/internal/ado/audit"
	"github.com/rangertaha/ado-mcp/internal/ado/boards"
	"github.com/rangertaha/ado-mcp/internal/ado/core"
	"github.com/rangertaha/ado-mcp/internal/ado/dashboards"
	"github.com/rangertaha/ado-mcp/internal/ado/deliveryplans"
	"github.com/rangertaha/ado-mcp/internal/ado/distributedtask"
	"github.com/rangertaha/ado-mcp/internal/ado/extension"
	"github.com/rangertaha/ado-mcp/internal/ado/favorites"
	"github.com/rangertaha/ado-mcp/internal/ado/git"
	"github.com/rangertaha/ado-mcp/internal/ado/graph"
	"github.com/rangertaha/ado-mcp/internal/ado/identities"
	"github.com/rangertaha/ado-mcp/internal/ado/macros"
	"github.com/rangertaha/ado-mcp/internal/ado/memberentitlement"
	"github.com/rangertaha/ado-mcp/internal/ado/notification"
	"github.com/rangertaha/ado-mcp/internal/ado/operations"
	"github.com/rangertaha/ado-mcp/internal/ado/pipelines"
	"github.com/rangertaha/ado-mcp/internal/ado/policy"
	"github.com/rangertaha/ado-mcp/internal/ado/processes"
	"github.com/rangertaha/ado-mcp/internal/ado/profile"
	"github.com/rangertaha/ado-mcp/internal/ado/release"
	"github.com/rangertaha/ado-mcp/internal/ado/repostats"
	"github.com/rangertaha/ado-mcp/internal/ado/search"
	"github.com/rangertaha/ado-mcp/internal/ado/security"
	"github.com/rangertaha/ado-mcp/internal/ado/serviceendpoint"
	"github.com/rangertaha/ado-mcp/internal/ado/servicehooks"
	adotest "github.com/rangertaha/ado-mcp/internal/ado/test"
	"github.com/rangertaha/ado-mcp/internal/ado/tfvc"
	"github.com/rangertaha/ado-mcp/internal/ado/wiki"
	"github.com/rangertaha/ado-mcp/internal/ado/wit"
	"github.com/rangertaha/ado-mcp/internal/client"
	"github.com/rangertaha/ado-mcp/internal/config"
	"github.com/rangertaha/ado-mcp/internal/notes"
	"github.com/rangertaha/ado-mcp/internal/prompts"
	"github.com/rangertaha/ado-mcp/internal/server"
	"github.com/rangertaha/ado-mcp/internal/sevenpace"
)

// Assemble builds the fully-configured server (all enabled toolsets, 7pace,
// the notes store, and prompts) and returns it with a cleanup function.
// version is reported to clients.
func Assemble(cfg *config.Config, version string) (*server.Server, func(), error) {
	if err := validateToolsets(cfg.Toolsets); err != nil {
		return nil, nil, err
	}

	clients, err := ado.NewClients(cfg.OrgURL, cfg.PAT, client.WithCacheTTL(cfg.CacheTTL))
	if err != nil {
		return nil, nil, err
	}

	srv := server.New("ado-mcp", version, cfg.ReadOnly)

	// Register every Azure DevOps toolset enabled by configuration.
	for _, ts := range toolsets() {
		if cfg.ToolsetEnabled(ts.Name) {
			ts.Register(srv, clients)
		}
	}

	// The 7pace client is built whenever 7pace is configured, independent of
	// the "sevenpace" toolset filter, since notes also optionally uses it
	// (nil when not configured). The sevenpace_* tools themselves are
	// registered only when the sevenpace toolset is also enabled.
	var sp *sevenpace.Client
	if cfg.SevenPaceEnabled() {
		sp, err = sevenpace.NewClient(cfg.SevenPaceBaseURL(), cfg.SevenPaceRestBaseURL(), cfg.SevenPaceToken, client.WithCacheTTL(cfg.CacheTTL))
		if err != nil {
			return nil, nil, err
		}
		if cfg.ToolsetEnabled(sevenpace.Name) {
			sevenpace.Register(srv, sp)
		}
	}

	// Diagnostics go to stderr; stdout is reserved for the MCP protocol.
	log.SetOutput(os.Stderr)

	// Open the local notes store (SQLite, under the user's app data dir)
	// and register its toolset. Failure is non-fatal.
	cleanup := func() {}
	if cfg.ToolsetEnabled(notes.Name) {
		if store, err := OpenJournal(cfg); err != nil {
			log.Printf("ado-mcp: opening notes store failed: %v; notes disabled", err)
		} else {
			cleanup = func() { _ = store.Close() }
			notes.RegisterTools(srv, store, sp)
		}
	}

	// Register the built-in workflow prompts.
	prompts.Register(srv)

	return srv, cleanup, nil
}

// OpenJournal ensures the data directory exists and opens the local notes
// store. It is shared by the assembled server and the `ado note` CLI commands
// so both open the store the same way.
func OpenJournal(cfg *config.Config) (*notes.Store, error) {
	if cfg.DataDir == "" {
		return nil, errors.New("data directory could not be resolved")
	}
	if err := cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	return notes.Open(notes.DBPath(cfg.DataDir))
}

// toolsets returns every Azure DevOps toolset registrar, in registration order.
// New service areas are added here.
func toolsets() []server.Toolset {
	return []server.Toolset{
		{Name: core.Name, Register: core.Register},
		{Name: wit.Name, Register: wit.Register},
		{Name: git.Name, Register: git.Register},
		{Name: pipelines.Name, Register: pipelines.Register},
		{Name: release.Name, Register: release.Register},
		{Name: adotest.Name, Register: adotest.Register},
		{Name: boards.Name, Register: boards.Register},
		{Name: artifacts.Name, Register: artifacts.Register},
		{Name: wiki.Name, Register: wiki.Register},
		{Name: graph.Name, Register: graph.Register},
		{Name: security.Name, Register: security.Register},
		{Name: servicehooks.Name, Register: servicehooks.Register},
		{Name: dashboards.Name, Register: dashboards.Register},
		{Name: audit.Name, Register: audit.Register},
		{Name: distributedtask.Name, Register: distributedtask.Register},
		{Name: serviceendpoint.Name, Register: serviceendpoint.Register},
		{Name: policy.Name, Register: policy.Register},
		{Name: search.Name, Register: search.Register},
		{Name: processes.Name, Register: processes.Register},
		{Name: memberentitlement.Name, Register: memberentitlement.Register},
		{Name: notification.Name, Register: notification.Register},
		{Name: extension.Name, Register: extension.Register},
		{Name: tfvc.Name, Register: tfvc.Register},
		{Name: advsec.Name, Register: advsec.Register},
		{Name: approvals.Name, Register: approvals.Register},
		{Name: identities.Name, Register: identities.Register},
		{Name: operations.Name, Register: operations.Register},
		{Name: profile.Name, Register: profile.Register},
		{Name: macros.Name, Register: macros.Register},
		{Name: repostats.Name, Register: repostats.Register},
		{Name: favorites.Name, Register: favorites.Register},
		{Name: deliveryplans.Name, Register: deliveryplans.Register},
	}
}

// validateToolsets checks every name in toolsets (as configured via
// ADO_TOOLSETS) against the known toolset names, returning an error listing
// any that are unrecognized.
//
// Without this check, a misspelled or nonexistent name (e.g. "cor" instead of
// "core", or a name that matches nothing at all) is silently accepted:
// ToolsetEnabled simply never matches it, so it contributes zero tools with
// no diagnostic. In the worst case a config value that matches no known
// toolset at all (and isn't "all") causes AllToolsets to report false, so
// *every* toolset - Azure DevOps, notes, and 7pace alike - is skipped and the
// server starts "successfully" exposing zero tools. That is silent enough to
// look like a working configuration, so it is validated eagerly at startup
// instead.
func validateToolsets(toolsets []string) error {
	valid := validToolsetNames()
	var unknown []string
	for _, t := range toolsets {
		if t == "all" {
			continue
		}
		if !valid[t] {
			unknown = append(unknown, t)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	return fmt.Errorf("%s: unrecognized toolset name(s): %s (valid names: %s, or \"all\")",
		config.EnvToolsets, strings.Join(unknown, ", "), strings.Join(sortedToolsetNames(valid), ", "))
}

// validToolsetNames returns every toolset name ToolsetEnabled can match,
// including the notes and 7pace toolsets registered outside the ado
// subpackage loop in toolsets().
func validToolsetNames() map[string]bool {
	names := make(map[string]bool, len(toolsets())+2)
	for _, ts := range toolsets() {
		names[ts.Name] = true
	}
	names[notes.Name] = true
	names[sevenpace.Name] = true
	return names
}

// sortedToolsetNames returns the keys of a toolset name set, sorted, for
// stable and readable error messages.
func sortedToolsetNames(names map[string]bool) []string {
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
