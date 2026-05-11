package meta

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// accountPath builds the act_{id} path segment, accepting both "act_123" and "123" inputs.
func accountPath(accountID string) string {
	if strings.HasPrefix(accountID, "act_") {
		return accountID
	}
	return "act_" + accountID
}

const (
	campaignFields = "id,name,status,effective_status,objective,daily_budget,lifetime_budget,budget_remaining,buying_type,bid_strategy,start_time,stop_time,created_time,updated_time"
	adsetFields    = "id,name,status,effective_status,campaign_id,daily_budget,lifetime_budget,budget_remaining,billing_event,optimization_goal,bid_amount,start_time,end_time,destination_type,promoted_object,created_time,updated_time"
	adFields       = "id,name,status,effective_status,adset_id,campaign_id,creative{id,name,object_story_id,effective_object_story_id,thumbnail_url},created_time,updated_time"
)

// ListCampaigns returns all campaigns on the account.
func (c *Client) ListCampaigns(ctx context.Context, accountID string, statusFilter []string) ([]map[string]any, error) {
	q := url.Values{}
	q.Set("fields", campaignFields)
	q.Set("limit", "100")
	if len(statusFilter) > 0 {
		// effective_status accepts a JSON-array filter param
		q.Set("effective_status", "["+strings.Join(quoteAll(statusFilter), ",")+"]")
	}

	var out []map[string]any
	err := c.Paginate(ctx, fmt.Sprintf("%s/campaigns", accountPath(accountID)), q, 5, &out)
	return out, err
}

// ListAdSets returns ad sets, optionally scoped to a specific campaign_id.
func (c *Client) ListAdSets(ctx context.Context, accountID, campaignID string, statusFilter []string) ([]map[string]any, error) {
	q := url.Values{}
	// targeting is a heavy field; include it because that's the whole point of inspecting an ad set
	q.Set("fields", adsetFields+",targeting")
	q.Set("limit", "100")
	if len(statusFilter) > 0 {
		q.Set("effective_status", "["+strings.Join(quoteAll(statusFilter), ",")+"]")
	}

	path := fmt.Sprintf("%s/adsets", accountPath(accountID))
	if campaignID != "" {
		// Scoping at campaign edge is more efficient than account-level + filter
		path = fmt.Sprintf("%s/adsets", campaignID)
	}

	var out []map[string]any
	err := c.Paginate(ctx, path, q, 5, &out)
	return out, err
}

// ListAds returns ads, optionally scoped to a campaign_id or adset_id.
func (c *Client) ListAds(ctx context.Context, accountID, campaignID, adsetID string, statusFilter []string) ([]map[string]any, error) {
	q := url.Values{}
	q.Set("fields", adFields)
	q.Set("limit", "100")
	if len(statusFilter) > 0 {
		q.Set("effective_status", "["+strings.Join(quoteAll(statusFilter), ",")+"]")
	}

	path := fmt.Sprintf("%s/ads", accountPath(accountID))
	switch {
	case adsetID != "":
		path = fmt.Sprintf("%s/ads", adsetID)
	case campaignID != "":
		path = fmt.Sprintf("%s/ads", campaignID)
	}

	var out []map[string]any
	err := c.Paginate(ctx, path, q, 5, &out)
	return out, err
}

func quoteAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = `"` + s + `"`
	}
	return out
}
