package meta

import (
	"context"
	"fmt"
	"net/url"
)

// ChangeEntityStatus sets the status on a campaign / adset / ad.
// status must be "ACTIVE" or "PAUSED" (the only safe transitions from a client).
func (c *Client) ChangeEntityStatus(ctx context.Context, entityID, status string) (map[string]any, error) {
	if status != "ACTIVE" && status != "PAUSED" {
		return nil, fmt.Errorf("status must be ACTIVE or PAUSED, got %q", status)
	}
	form := url.Values{}
	form.Set("status", status)

	var out map[string]any
	if err := c.Post(ctx, entityID, form, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ChangeEntityBudget updates daily_budget or lifetime_budget on campaign or adset.
// amount is in the account's currency MINOR units (USD cents, BDT poisha, etc.) per Graph API convention.
// Pass exactly one of daily / lifetime.
func (c *Client) ChangeEntityBudget(ctx context.Context, entityID string, dailyMinor, lifetimeMinor int64) (map[string]any, error) {
	if (dailyMinor == 0) == (lifetimeMinor == 0) {
		return nil, fmt.Errorf("pass exactly one of dailyMinor or lifetimeMinor")
	}
	form := url.Values{}
	if dailyMinor > 0 {
		form.Set("daily_budget", fmt.Sprintf("%d", dailyMinor))
	} else {
		form.Set("lifetime_budget", fmt.Sprintf("%d", lifetimeMinor))
	}

	var out map[string]any
	if err := c.Post(ctx, entityID, form, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateEntity is the escape hatch: arbitrary field patch on any campaign/adset/ad.
// Use sparingly; prefer the typed helpers above where possible.
func (c *Client) UpdateEntity(ctx context.Context, entityID string, fields map[string]any) (map[string]any, error) {
	return c.PostJSONFieldsResult(ctx, entityID, fields)
}

// PostJSONFieldsResult is PostJSONFields but returns the decoded response.
func (c *Client) PostJSONFieldsResult(ctx context.Context, path string, fields map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := c.PostJSONFields(ctx, path, fields, &out); err != nil {
		return nil, err
	}
	return out, nil
}
