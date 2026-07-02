// SPDX-License-Identifier: MIT

package notification

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the notification tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "notification_list_subscriptions", Title: "List subscriptions",
		Description: "List the notification subscriptions in the organization, optionally filtered by target identity, publisher, or subscriber, and optionally including subscriptions otherwise unavailable to the caller."}, svc.listSubscriptions)
	server.Register(s, server.ToolDef{Name: "notification_get_subscription", Title: "Get subscription",
		Description: "Get a single notification subscription by ID."}, svc.getSubscription)
	server.Register(s, server.ToolDef{Name: "notification_create_subscription", Title: "Create subscription",
		Description: "Create a notification subscription from a raw body (description, filter, channel, etc., per the ADO subscription schema).", Write: true}, svc.createSubscription)
	server.Register(s, server.ToolDef{Name: "notification_update_subscription", Title: "Update subscription",
		Description: "Update an existing notification subscription from a raw body.", Write: true, Idempotent: true}, svc.updateSubscription)
	server.Register(s, server.ToolDef{Name: "notification_delete_subscription", Title: "Delete subscription",
		Description: "Delete a notification subscription by ID.", Write: true, Destructive: true, Idempotent: true}, svc.deleteSubscription)
	server.Register(s, server.ToolDef{Name: "notification_list_event_types", Title: "List event types",
		Description: "List the available notification event types in the organization."}, svc.listEventTypes)
}

// EmptyInput is used by tools that take no arguments.
type EmptyInput struct{}

// GetSubscriptionInput identifies a notification subscription to retrieve.
type GetSubscriptionInput struct {
	SubscriptionID string `json:"subscriptionId" jsonschema:"the notification subscription ID"`
}

// ListSubscriptionsInput filters notification subscriptions.
type ListSubscriptionsInput struct {
	TargetID           string `json:"targetId,omitempty" jsonschema:"filter to subscriptions targeting this identity ID (optional)"`
	PublisherID        string `json:"publisherId,omitempty" jsonschema:"filter to subscriptions for this publisher, e.g. tfs (optional)"`
	SubscriberFilter   string `json:"subscriberFilter,omitempty" jsonschema:"filter to subscriptions for this subscriber identity ID (optional)"`
	IncludeUnavailable bool   `json:"includeUnavailable,omitempty" jsonschema:"include subscriptions the caller cannot manage directly (optional)"`
}

// CreateSubscriptionInput carries the raw notification subscription body.
type CreateSubscriptionInput struct {
	Body map[string]any `json:"body" jsonschema:"the notification subscription definition (description, filter, channel, etc.), per the ADO subscription schema"`
}

// UpdateSubscriptionInput identifies a subscription and carries the raw update body.
type UpdateSubscriptionInput struct {
	SubscriptionID string         `json:"subscriptionId" jsonschema:"the notification subscription ID"`
	Body           map[string]any `json:"body" jsonschema:"the notification subscription fields to update"`
}

// DeleteSubscriptionInput identifies a notification subscription to delete.
type DeleteSubscriptionInput struct {
	SubscriptionID string `json:"subscriptionId" jsonschema:"the notification subscription ID"`
}

// --- Tool handlers ---

func (s *service) listSubscriptions(ctx context.Context, _ *mcp.CallToolRequest, in ListSubscriptionsInput) (*mcp.CallToolResult, server.ListResult[NotificationSubscription], error) {
	out, err := s.ListSubscriptions(ctx, in.TargetID, in.PublisherID, in.SubscriberFilter, in.IncludeUnavailable)
	return nil, server.List(out), err
}

func (s *service) getSubscription(ctx context.Context, _ *mcp.CallToolRequest, in GetSubscriptionInput) (*mcp.CallToolResult, *NotificationSubscription, error) {
	out, err := s.GetSubscription(ctx, in.SubscriptionID)
	return nil, out, err
}

func (s *service) createSubscription(ctx context.Context, _ *mcp.CallToolRequest, in CreateSubscriptionInput) (*mcp.CallToolResult, *NotificationSubscription, error) {
	out, err := s.CreateSubscription(ctx, in.Body)
	return nil, out, err
}

func (s *service) updateSubscription(ctx context.Context, _ *mcp.CallToolRequest, in UpdateSubscriptionInput) (*mcp.CallToolResult, *NotificationSubscription, error) {
	out, err := s.UpdateSubscription(ctx, in.SubscriptionID, in.Body)
	return nil, out, err
}

func (s *service) deleteSubscription(ctx context.Context, _ *mcp.CallToolRequest, in DeleteSubscriptionInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := s.DeleteSubscription(ctx, in.SubscriptionID); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}

func (s *service) listEventTypes(ctx context.Context, _ *mcp.CallToolRequest, _ EmptyInput) (*mcp.CallToolResult, server.ListResult[EventType], error) {
	out, err := s.ListEventTypes(ctx)
	return nil, server.List(out), err
}
