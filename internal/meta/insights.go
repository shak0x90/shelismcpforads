package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// InsightsParams controls a single insights query against Meta's Marketing API.
//
// EntityID can be an act_{id}, campaign_id, adset_id, or ad_id — the API auto-routes.
// Level controls aggregation: "account" | "campaign" | "adset" | "ad".
// DatePreset is e.g. "last_7d", "last_30d", "last_90d", "maximum".
// TimeRange (since/until ISO dates) overrides DatePreset if set.
// TimeIncrement="1" returns one row per day (use for daily trends).
type InsightsParams struct {
	EntityID      string
	Level         string
	Fields        string // comma-separated; falls back to a useful default
	DatePreset    string
	Since         string
	Until         string
	TimeIncrement string // "" for full-window aggregate, "1" for daily
	Filtering     string // raw JSON array string for /insights?filtering=
	Breakdowns    string // e.g. "age,gender", "publisher_platform"
}

const insightsDefaultFields = "campaign_name,adset_name,ad_name,spend,impressions,clicks,ctr,cpc,cpm,frequency,reach,actions,action_values,cost_per_action_type"

// Insights fetches /insights for any entity. Returns the raw rows; caller decides
// how to render. Pagination is followed up to 10 pages (Meta's max page size is 1000+
// rows, so 10 pages is comfortably enough for daily windows up to a few years).
func (c *Client) Insights(ctx context.Context, p InsightsParams) ([]map[string]any, error) {
	if p.EntityID == "" {
		return nil, fmt.Errorf("EntityID required")
	}

	q := url.Values{}
	if p.Fields == "" {
		q.Set("fields", insightsDefaultFields)
	} else {
		q.Set("fields", p.Fields)
	}
	if p.Level != "" {
		q.Set("level", p.Level)
	}
	if p.TimeIncrement != "" {
		q.Set("time_increment", p.TimeIncrement)
	}
	if p.Filtering != "" {
		q.Set("filtering", p.Filtering)
	}
	if p.Breakdowns != "" {
		q.Set("breakdowns", p.Breakdowns)
	}

	// Date selection: explicit range > preset > nothing (defaults to last_30d)
	switch {
	case p.Since != "" && p.Until != "":
		tr := map[string]string{"since": p.Since, "until": p.Until}
		b, _ := json.Marshal(tr)
		q.Set("time_range", string(b))
	case p.DatePreset != "":
		q.Set("date_preset", p.DatePreset)
	default:
		q.Set("date_preset", "last_30d")
	}

	q.Set("limit", "500")

	path := fmt.Sprintf("%s/insights", p.EntityID)
	// Account-level entities need the act_ prefix; campaigns/adsets/ads are bare numeric IDs
	if !startsWithAct(p.EntityID) && p.Level == "account" {
		path = fmt.Sprintf("%s/insights", accountPath(p.EntityID))
	}

	var out []map[string]any
	err := c.Paginate(ctx, path, q, 10, &out)
	return out, err
}

func startsWithAct(id string) bool {
	return len(id) >= 4 && id[:4] == "act_"
}
