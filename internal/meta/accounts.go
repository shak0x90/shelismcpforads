package meta

import (
	"context"
	"net/url"
)

// ListAdAccounts returns ad accounts the access token can manage.
// Equivalent of: GET /me/adaccounts?fields=...
func (c *Client) ListAdAccounts(ctx context.Context) ([]map[string]any, error) {
	q := url.Values{}
	q.Set("fields", "id,account_id,name,account_status,currency,timezone_name,business{id,name},funding_source_details")
	q.Set("limit", "100")

	var out []map[string]any
	if err := c.Paginate(ctx, "me/adaccounts", q, 5, &out); err != nil {
		return nil, err
	}
	return out, nil
}
