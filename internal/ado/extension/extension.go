// SPDX-License-Identifier: MIT

// Package extension exposes the Azure DevOps Extension Management service:
// listing and retrieving extensions installed in the organization.
package extension

import (
	"context"
	"net/http"
	"net/url"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "extension"

// apiVersion is the preview API version required by the extension
// management endpoints.
const apiVersion = "7.1-preview.1"

// service wraps the Azure DevOps clients for Extension Management operations.
type service struct {
	c *ado.Clients
}

// --- Domain types ---

// InstalledExtension describes an extension installed in the organization.
type InstalledExtension struct {
	ExtensionID   string        `json:"extensionId,omitempty"`
	ExtensionName string        `json:"extensionName,omitempty"`
	PublisherID   string        `json:"publisherId,omitempty"`
	PublisherName string        `json:"publisherName,omitempty"`
	Version       string        `json:"version,omitempty"`
	Flags         any           `json:"flags,omitempty"`
	InstallState  *InstallState `json:"installState,omitempty"`
}

// InstallState describes the current state of an installed extension.
type InstallState struct {
	Flags              string `json:"flags,omitempty"`
	InstallationIssues any    `json:"installationIssues,omitempty"`
	LastUpdated        string `json:"lastUpdated,omitempty"`
}

// --- Extension operations ---

// ListInstalled returns all extensions installed in the organization. The
// endpoint responds with the standard {"count":N,"value":[...]} envelope.
// includeDisabled, includeErrors and includeInstallationIssues optionally
// broaden the result to include disabled extensions, extensions with errors,
// and extensions with installation issues respectively.
func (s *service) ListInstalled(ctx context.Context, includeDisabled, includeErrors, includeInstallationIssues bool) ([]InstalledExtension, error) {
	q := url.Values{}
	if includeDisabled {
		q.Set("includeDisabledExtensions", "true")
	}
	if includeErrors {
		q.Set("includeErrors", "true")
	}
	if includeInstallationIssues {
		q.Set("includeInstallationIssues", "true")
	}
	var out client.List[InstalledExtension]
	if err := s.c.ExtMgmt.GetJSONVersion(ctx, "/_apis/extensionmanagement/installedextensions", q, &out, apiVersion); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// Get retrieves a single installed extension by its publisher and extension
// identifiers.
func (s *service) Get(ctx context.Context, publisherID, extensionID string) (*InstalledExtension, error) {
	path := "/_apis/extensionmanagement/installedextensionsbyname/" +
		url.PathEscape(publisherID) + "/" + url.PathEscape(extensionID)
	var out InstalledExtension
	if err := s.c.ExtMgmt.GetJSONVersion(ctx, path, nil, &out, apiVersion); err != nil {
		return nil, err
	}
	return &out, nil
}

// Install installs an extension for the organization.
func (s *service) Install(ctx context.Context, publisherName, extensionName string) (*InstalledExtension, error) {
	path := "/_apis/extensionmanagement/installedextensionsbyname/" +
		url.PathEscape(publisherName) + "/" + url.PathEscape(extensionName)
	var out InstalledExtension
	if _, err := s.c.ExtMgmt.Do(ctx, client.Request{
		Method:     http.MethodPost,
		Path:       path,
		APIVersion: apiVersion,
		Out:        &out,
	}); err != nil {
		return nil, err
	}
	return &out, nil
}

// Uninstall removes an installed extension from the organization.
func (s *service) Uninstall(ctx context.Context, publisherName, extensionName string) error {
	path := "/_apis/extensionmanagement/installedextensionsbyname/" +
		url.PathEscape(publisherName) + "/" + url.PathEscape(extensionName)
	_, err := s.c.ExtMgmt.Do(ctx, client.Request{
		Method:     http.MethodDelete,
		Path:       path,
		APIVersion: apiVersion,
	})
	return err
}

// SetState enables or disables an installed extension. enabled=true maps to
// the "none" flag (enabled); enabled=false maps to "disabled".
//
// The real "Installed Extensions - Update" endpoint takes no publisher/
// extension path segments (unlike Get/Install/Uninstall, which use the
// "installedextensionsbyname/{publisher}/{extension}" family) and requires
// the full InstalledExtension object in its body, not just installState --
// confirmed against Microsoft's REST API docs. So this fetches the current
// extension first and PATCHes it back with installState changed.
func (s *service) SetState(ctx context.Context, publisherName, extensionName string, enabled bool) (*InstalledExtension, error) {
	ext, err := s.Get(ctx, publisherName, extensionName)
	if err != nil {
		return nil, err
	}
	flags := "disabled"
	if enabled {
		flags = "none"
	}
	ext.InstallState = &InstallState{Flags: flags}
	var out InstalledExtension
	if _, err := s.c.ExtMgmt.Do(ctx, client.Request{
		Method:     http.MethodPatch,
		Path:       "/_apis/extensionmanagement/installedextensions",
		Body:       ext,
		APIVersion: apiVersion,
		Out:        &out,
	}); err != nil {
		return nil, err
	}
	return &out, nil
}
