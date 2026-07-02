// SPDX-License-Identifier: MIT

// Package notification exposes the Azure DevOps Notification service:
// listing, inspecting, creating, updating, and deleting notification
// subscriptions, and listing the available notification event types for
// the organization.
package notification

import (
	"context"
	"fmt"
	"net/url"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "notification"

// service holds the Azure DevOps host clients used by this area.
type service struct{ c *ado.Clients }

// --- Domain types ---

// NotificationSubscription represents a notification subscription that
// delivers events to a subscriber over a channel, subject to a filter.
type NotificationSubscription struct {
	ID          string `json:"id"`
	Description string `json:"description,omitempty"`
	Subscriber  any    `json:"subscriber,omitempty"`
	Channel     any    `json:"channel,omitempty"`
	Filter      any    `json:"filter,omitempty"`
	Status      string `json:"status,omitempty"`
}

// EventType describes a notification event type that subscriptions can target.
type EventType struct {
	ID          string `json:"id"`
	Name        string `json:"name,omitempty"`
	Category    any    `json:"category,omitempty"`
	Description string `json:"description,omitempty"`
}

// --- Notification operations ---

// ListSubscriptions returns the notification subscriptions for the
// organization, optionally filtered by target identity.
//
// The real "Subscriptions - List" endpoint's only documented query
// parameters are targetId, ids, and queryFlags — publisherId, subscriberId,
// and includeUnavailable are not supported on this GET endpoint (publisher/
// subscriber-based filtering requires the separate POST
// /_apis/notification/subscriptionsquery endpoint with a request body, not
// implemented here); removed rather than left as dead, silently-ignored
// params (found by review).
func (s *service) ListSubscriptions(ctx context.Context, targetID string) ([]NotificationSubscription, error) {
	q := url.Values{}
	if targetID != "" {
		q.Set("targetId", targetID)
	}
	var out client.List[NotificationSubscription]
	if err := s.c.Org.GetJSON(ctx, "/_apis/notification/subscriptions", q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// GetSubscription returns a single notification subscription by its ID.
func (s *service) GetSubscription(ctx context.Context, subscriptionID string) (*NotificationSubscription, error) {
	var out NotificationSubscription
	path := fmt.Sprintf("/_apis/notification/subscriptions/%s", url.PathEscape(subscriptionID))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateSubscription creates a notification subscription from a raw body.
func (s *service) CreateSubscription(ctx context.Context, body map[string]any) (*NotificationSubscription, error) {
	var out NotificationSubscription
	if err := s.c.Org.PostJSON(ctx, "/_apis/notification/subscriptions", nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateSubscription updates an existing notification subscription from a raw body.
func (s *service) UpdateSubscription(ctx context.Context, subscriptionID string, body map[string]any) (*NotificationSubscription, error) {
	var out NotificationSubscription
	path := fmt.Sprintf("/_apis/notification/subscriptions/%s", url.PathEscape(subscriptionID))
	if err := s.c.Org.PatchJSON(ctx, path, nil, body, &out, ""); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteSubscription deletes a notification subscription by its ID.
func (s *service) DeleteSubscription(ctx context.Context, subscriptionID string) error {
	path := fmt.Sprintf("/_apis/notification/subscriptions/%s", url.PathEscape(subscriptionID))
	return s.c.Org.Delete(ctx, path, nil, nil)
}

// ListEventTypes returns the available notification event types.
func (s *service) ListEventTypes(ctx context.Context) ([]EventType, error) {
	var out client.List[EventType]
	if err := s.c.Org.GetJSON(ctx, "/_apis/notification/eventtypes", nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}
