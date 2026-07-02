// SPDX-License-Identifier: MIT

package extension

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the extension management tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "extension_list_installed", Title: "List installed extensions",
		Description: "List all extensions installed in the Azure DevOps organization, optionally including disabled extensions, extensions with errors, and extensions with installation issues."}, svc.listInstalled)

	server.Register(s, server.ToolDef{Name: "extension_get", Title: "Get installed extension",
		Description: "Get a single installed extension by its publisher and extension identifiers."}, svc.get)

	server.Register(s, server.ToolDef{Name: "extension_install", Title: "Install extension",
		Description: "Install an extension for the Azure DevOps organization.", Write: true, Idempotent: true}, svc.install)

	server.Register(s, server.ToolDef{Name: "extension_uninstall", Title: "Uninstall extension",
		Description: "Uninstall an extension from the Azure DevOps organization.", Write: true, Destructive: true, Idempotent: true}, svc.uninstall)

	server.Register(s, server.ToolDef{Name: "extension_set_state", Title: "Enable or disable extension",
		Description: "Enable or disable an installed extension.", Write: true, Idempotent: true}, svc.setState)
}

// --- Tool input types ---

// EmptyInput is used by tools that take no arguments.
type EmptyInput struct{}

// GetInput identifies an installed extension to retrieve.
type GetInput struct {
	PublisherID string `json:"publisherId" jsonschema:"identifier of the extension publisher"`
	ExtensionID string `json:"extensionId" jsonschema:"identifier of the extension"`
}

// ListInstalledInput filters the installed extensions list.
type ListInstalledInput struct {
	IncludeDisabled           bool `json:"includeDisabled,omitempty" jsonschema:"include disabled extensions (optional)"`
	IncludeErrors             bool `json:"includeErrors,omitempty" jsonschema:"include extensions with errors (optional)"`
	IncludeInstallationIssues bool `json:"includeInstallationIssues,omitempty" jsonschema:"include extensions with installation issues (optional)"`
}

// InstallInput identifies an extension to install.
type InstallInput struct {
	PublisherName string `json:"publisherName" jsonschema:"identifier of the extension publisher"`
	ExtensionName string `json:"extensionName" jsonschema:"identifier of the extension"`
}

// UninstallInput identifies an extension to uninstall.
type UninstallInput struct {
	PublisherName string `json:"publisherName" jsonschema:"identifier of the extension publisher"`
	ExtensionName string `json:"extensionName" jsonschema:"identifier of the extension"`
}

// SetStateInput identifies an extension and the desired enabled state.
type SetStateInput struct {
	PublisherName string `json:"publisherName" jsonschema:"identifier of the extension publisher"`
	ExtensionName string `json:"extensionName" jsonschema:"identifier of the extension"`
	Enabled       bool   `json:"enabled" jsonschema:"true to enable the extension, false to disable it"`
}

// --- Tool handlers ---

func (s *service) listInstalled(ctx context.Context, _ *mcp.CallToolRequest, in ListInstalledInput) (*mcp.CallToolResult, server.ListResult[InstalledExtension], error) {
	out, err := s.ListInstalled(ctx, in.IncludeDisabled, in.IncludeErrors, in.IncludeInstallationIssues)
	return nil, server.List(out), err
}

func (s *service) get(ctx context.Context, _ *mcp.CallToolRequest, in GetInput) (*mcp.CallToolResult, *InstalledExtension, error) {
	out, err := s.Get(ctx, in.PublisherID, in.ExtensionID)
	return nil, out, err
}

func (s *service) install(ctx context.Context, _ *mcp.CallToolRequest, in InstallInput) (*mcp.CallToolResult, *InstalledExtension, error) {
	out, err := s.Install(ctx, in.PublisherName, in.ExtensionName)
	return nil, out, err
}

func (s *service) uninstall(ctx context.Context, _ *mcp.CallToolRequest, in UninstallInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := s.Uninstall(ctx, in.PublisherName, in.ExtensionName); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}

func (s *service) setState(ctx context.Context, _ *mcp.CallToolRequest, in SetStateInput) (*mcp.CallToolResult, *InstalledExtension, error) {
	out, err := s.SetState(ctx, in.PublisherName, in.ExtensionName, in.Enabled)
	return nil, out, err
}
