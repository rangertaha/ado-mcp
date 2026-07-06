// SPDX-License-Identifier: MIT

// Command ado is the Azure DevOps command-line tool. It runs the Model Context
// Protocol server (`ado mcp`), checks connectivity (`ado test`), and manages the
// local notes store (`ado note ...`).
//
// Azure DevOps configuration is read from the environment (see package config).
// The `mcp` command communicates over stdio, the transport expected by MCP
// clients such as Claude Desktop/Code and Cursor.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/urfave/cli/v3"

	"github.com/rangertaha/ado-mcp/internal"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/ado/profile"
	"github.com/rangertaha/ado-mcp/internal/app"
	"github.com/rangertaha/ado-mcp/internal/config"
	"github.com/rangertaha/ado-mcp/internal/notes"
)

func main() {
	cmd := &cli.Command{
		Name:    "ado",
		Usage:   "Azure DevOps from the command line and as an MCP server",
		Version: internal.Version(),
		// A bare `ado` (no subcommand) runs the MCP server, matching the old
		// ado-mcp binary so existing MCP client configs keep working.
		Action: runMCP,
		Commands: []*cli.Command{
			mcpCommand(),
			testCommand(),
			noteCommand(),
		},
		// Print errors ourselves (once) so the MCP stdio stream is never touched.
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "ado: %v\n", err)
		os.Exit(1)
	}
}

// mcpCommand runs the MCP server over stdio.
func mcpCommand() *cli.Command {
	return &cli.Command{
		Name:   "mcp",
		Usage:  "Run the MCP server over stdio (for Claude Desktop/Code, Cursor, ...)",
		Action: runMCP,
	}
}

// runMCP assembles and serves the MCP server over stdio. It backs both the
// `mcp` subcommand and a bare `ado` invocation.
func runMCP(ctx context.Context, _ *cli.Command) error {
	// Load a local .env file (if present) before reading configuration, so
	// credentials can live in a dotenv file for local development. Real shell
	// variables take precedence over the file.
	if err := config.LoadEnvFile(config.EnvFile); err != nil {
		log.Printf("ado: reading %s: %v", config.EnvFile, err)
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("configuration error:\n%w", err)
	}

	ver := internal.Version()
	srv, cleanup, err := app.Assemble(cfg, ver)
	if err != nil {
		return err
	}
	defer cleanup()

	log.Printf("ado-mcp %s starting: %d tools, %d prompts across toolsets %v (read-only=%v, home=%s)",
		ver, srv.ToolCount(), srv.PromptCount(), srv.Toolsets(), cfg.ReadOnly, cfg.HomeDir)

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := srv.Run(ctx, &mcp.StdioTransport{}); err != nil {
		// A canceled context here means the SIGINT/SIGTERM handler above
		// fired: that is the normal way an MCP client/host stops this stdio
		// subprocess, not a failure. Treat it as a clean shutdown so main()
		// doesn't print a spurious error and exit 1 on every ordinary stop.
		if errors.Is(err, context.Canceled) {
			log.Printf("ado-mcp: shutting down")
			return nil
		}
		return err
	}
	return nil
}

// testCommand verifies connectivity and credentials against Azure DevOps.
func testCommand() *cli.Command {
	return &cli.Command{
		Name:  "test",
		Usage: "Test connectivity and credentials against Azure DevOps",
		Action: func(ctx context.Context, _ *cli.Command) error {
			if err := config.LoadEnvFile(config.EnvFile); err != nil {
				log.Printf("ado: reading %s: %v", config.EnvFile, err)
			}

			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("configuration error:\n%w", err)
			}

			clients, err := ado.NewClients(cfg.OrgURL, cfg.PAT)
			if err != nil {
				return err
			}

			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()

			me, err := profile.Check(ctx, clients)
			if err != nil {
				return fmt.Errorf("connecting to %s: %w", cfg.OrgURL, err)
			}

			fmt.Printf("OK  connected to %s\n", cfg.OrgURL)
			who := me.DisplayName
			if me.EmailAddress != "" {
				who = fmt.Sprintf("%s <%s>", who, me.EmailAddress)
			}
			fmt.Printf("    authenticated as %s\n", who)
			fmt.Printf("    read-only=%v\n", cfg.ReadOnly)
			return nil
		},
	}
}

// noteCommand groups the local notes store subcommands.
func noteCommand() *cli.Command {
	return &cli.Command{
		Name:  "note",
		Usage: "Manage the local notes store",
		Commands: []*cli.Command{
			noteAddCommand(),
			noteListCommand(),
			noteUpdateCommand(),
			noteDeleteCommand(),
		},
	}
}

// noteDimensionFlags are the tag-like fields shared by add/update.
func noteDimensionFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "start", Usage: "session start, RFC3339 (e.g. 2026-06-29T09:00:00Z)"},
		&cli.StringFlag{Name: "stop", Usage: "session stop, RFC3339"},
		&cli.StringFlag{Name: "body", Usage: "full note body"},
		&cli.StringFlag{Name: "project", Aliases: []string{"p"}, Usage: "project"},
		&cli.StringFlag{Name: "env", Usage: "environment"},
		&cli.StringFlag{Name: "service", Usage: "service"},
		&cli.StringFlag{Name: "version", Usage: "version"},
		&cli.StringFlag{Name: "repo", Usage: "repository"},
		&cli.StringFlag{Name: "branch", Usage: "branch"},
		&cli.StringFlag{Name: "users", Usage: "comma-separated identities"},
	}
}

func noteAddCommand() *cli.Command {
	return &cli.Command{
		Name:      "add",
		Usage:     "Add a note",
		ArgsUsage: "<summary...>",
		Flags: append([]cli.Flag{
			&cli.StringFlag{Name: "date", Usage: "note date, YYYY-MM-DD (default today)"},
		}, noteDimensionFlags()...),
		Action: func(_ context.Context, cmd *cli.Command) error {
			summary := strings.TrimSpace(strings.Join(cmd.Args().Slice(), " "))
			if summary == "" {
				return fmt.Errorf(`a summary is required, e.g. ado note add "fixed the deploy pipeline"`)
			}
			date := cmd.String("date")
			if date == "" {
				date = time.Now().Format("2006-01-02")
			}
			start, err := parseNoteTime(cmd.String("start"))
			if err != nil {
				return err
			}
			stop, err := parseNoteTime(cmd.String("stop"))
			if err != nil {
				return err
			}

			store, closeStore, err := openStore()
			if err != nil {
				return err
			}
			defer closeStore()

			n, err := store.Add(&notes.Note{
				Date:    date,
				Start:   start,
				Stop:    stop,
				Summary: summary,
				Body:    cmd.String("body"),
				Project: cmd.String("project"),
				Env:     cmd.String("env"),
				Service: cmd.String("service"),
				Version: cmd.String("version"),
				Repo:    cmd.String("repo"),
				Branch:  cmd.String("branch"),
				Users:   cmd.String("users"),
			})
			if err != nil {
				return err
			}
			fmt.Printf("added #%d  %s  %s\n", n.ID, n.Date, n.Summary)
			return nil
		},
	}
}

func noteListCommand() *cli.Command {
	return &cli.Command{
		Name:  "list",
		Usage: "List notes (newest first)",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "date", Usage: "exact note date, YYYY-MM-DD"},
			&cli.StringFlag{Name: "from", Usage: "inclusive lower bound, YYYY-MM-DD"},
			&cli.StringFlag{Name: "to", Usage: "inclusive upper bound, YYYY-MM-DD"},
			&cli.StringFlag{Name: "project", Aliases: []string{"p"}, Usage: "filter by project"},
			&cli.StringFlag{Name: "env", Usage: "filter by environment"},
			&cli.StringFlag{Name: "service", Usage: "filter by service"},
			&cli.StringFlag{Name: "version", Usage: "filter by version"},
			&cli.StringFlag{Name: "repo", Usage: "filter by repository"},
			&cli.StringFlag{Name: "branch", Usage: "filter by branch"},
			&cli.StringFlag{Name: "user", Usage: "filter by user"},
			&cli.StringFlag{Name: "search", Usage: "free-text search over summary/body"},
			&cli.IntFlag{Name: "limit", Value: 200, Usage: "maximum rows to return"},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			store, closeStore, err := openStore()
			if err != nil {
				return err
			}
			defer closeStore()

			list, err := store.List(notes.ListFilter{
				Date:    cmd.String("date"),
				From:    cmd.String("from"),
				To:      cmd.String("to"),
				Project: cmd.String("project"),
				Env:     cmd.String("env"),
				Service: cmd.String("service"),
				Version: cmd.String("version"),
				Repo:    cmd.String("repo"),
				Branch:  cmd.String("branch"),
				User:    cmd.String("user"),
				Search:  cmd.String("search"),
				Limit:   cmd.Int("limit"),
			})
			if err != nil {
				return err
			}
			if len(list) == 0 {
				fmt.Println("no notes")
				return nil
			}
			for _, n := range list {
				project := n.Project
				if project == "" {
					project = "-"
				}
				fmt.Printf("#%-4d %s  %-14s  %s\n", n.ID, n.Date, project, n.Summary)
			}
			return nil
		},
	}
}

func noteUpdateCommand() *cli.Command {
	return &cli.Command{
		Name:      "update",
		Usage:     "Update fields of a note",
		ArgsUsage: "<id>",
		Flags: append([]cli.Flag{
			&cli.StringFlag{Name: "summary", Aliases: []string{"s"}, Usage: "short summary"},
			&cli.StringFlag{Name: "date", Usage: "note date, YYYY-MM-DD"},
		}, noteDimensionFlags()...),
		Action: func(_ context.Context, cmd *cli.Command) error {
			id, err := parseID(cmd.Args().First())
			if err != nil {
				return err
			}

			changes := map[string]any{}
			if cmd.IsSet("summary") {
				changes["summary"] = cmd.String("summary")
			}
			if cmd.IsSet("date") {
				changes["date"] = cmd.String("date")
			}
			if cmd.IsSet("start") {
				start, err := parseNoteTime(cmd.String("start"))
				if err != nil {
					return err
				}
				changes["start"] = start
			}
			if cmd.IsSet("stop") {
				stop, err := parseNoteTime(cmd.String("stop"))
				if err != nil {
					return err
				}
				changes["stop"] = stop
			}
			if cmd.IsSet("body") {
				changes["body"] = cmd.String("body")
			}
			if cmd.IsSet("project") {
				changes["project"] = cmd.String("project")
			}
			if cmd.IsSet("env") {
				changes["env"] = cmd.String("env")
			}
			if cmd.IsSet("service") {
				changes["service"] = cmd.String("service")
			}
			if cmd.IsSet("version") {
				changes["version"] = cmd.String("version")
			}
			if cmd.IsSet("repo") {
				changes["repo"] = cmd.String("repo")
			}
			if cmd.IsSet("branch") {
				changes["branch"] = cmd.String("branch")
			}
			if cmd.IsSet("users") {
				changes["users"] = cmd.String("users")
			}
			if len(changes) == 0 {
				return fmt.Errorf("nothing to update; pass at least one field flag (see ado note update --help)")
			}

			store, closeStore, err := openStore()
			if err != nil {
				return err
			}
			defer closeStore()

			n, err := store.Update(id, changes)
			if err != nil {
				return err
			}
			fmt.Printf("updated #%d  %s  %s\n", n.ID, n.Date, n.Summary)
			return nil
		},
	}
}

func noteDeleteCommand() *cli.Command {
	return &cli.Command{
		Name:      "delete",
		Aliases:   []string{"rm"},
		Usage:     "Delete a note",
		ArgsUsage: "<id>",
		Action: func(_ context.Context, cmd *cli.Command) error {
			id, err := parseID(cmd.Args().First())
			if err != nil {
				return err
			}
			store, closeStore, err := openStore()
			if err != nil {
				return err
			}
			defer closeStore()

			if err := store.Delete(id); err != nil {
				return err
			}
			fmt.Printf("deleted #%d\n", id)
			return nil
		},
	}
}

// openStore resolves the local data directory and opens the notes store.
// It does not require Azure DevOps credentials.
func openStore() (*notes.Store, func(), error) {
	// Load .env (if present) so ADO_MCP_HOME set only there (not exported to
	// the shell) is honored, matching runMCP/testCommand and keeping `ado
	// note` pointed at the same data directory as `ado mcp`.
	if err := config.LoadEnvFile(config.EnvFile); err != nil {
		log.Printf("ado: reading %s: %v", config.EnvFile, err)
	}
	_, data, err := config.Dirs()
	if err != nil {
		return nil, nil, err
	}
	store, err := app.OpenJournal(&config.Config{DataDir: data})
	if err != nil {
		return nil, nil, err
	}
	return store, func() { _ = store.Close() }, nil
}

// parseID parses a positional note ID.
func parseID(s string) (uint, error) {
	if strings.TrimSpace(s) == "" {
		return 0, fmt.Errorf("a note ID is required, e.g. ado note delete 12")
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid note ID %q", s)
	}
	return uint(n), nil
}

// parseNoteTime parses an RFC3339 timestamp flag value, returning nil for an
// empty string.
func parseNoteTime(s string) (*time.Time, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil, fmt.Errorf("invalid time %q, want RFC3339 (e.g. 2026-06-29T09:00:00Z): %w", s, err)
	}
	return &t, nil
}
