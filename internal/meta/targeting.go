package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// SearchTargeting hits Meta's /search?type=... endpoint to find valid targeting option IDs.
// searchType is one of: adinterest, adgeolocation, adworkemployer, adworkposition, etc.
// Use ConvenientSearchType to map our friendly names ("interests","behaviors","geolocation") to Meta's.
func (c *Client) SearchTargeting(ctx context.Context, searchType, query string, locationTypes []string) (map[string]any, error) {
	q := url.Values{}
	q.Set("type", ConvenientSearchType(searchType))
	q.Set("q", query)
	q.Set("limit", "50")
	if len(locationTypes) > 0 && searchType == "geolocation" {
		b, _ := json.Marshal(locationTypes)
		q.Set("location_types", string(b))
	}
	// For behaviors / life_events / industries / income, Meta uses category endpoints
	// rather than free-text search. We route those separately.
	if isCategoryListing(searchType) {
		return c.targetingCategoryList(ctx, searchType, query)
	}

	var raw map[string]any
	if err := c.Get(ctx, "search", q, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// targetingCategoryList returns the full taxonomy for behaviors/income/life_events/industries
// (these aren't free-text-searchable in Graph API; Meta returns the whole tree and clients filter).
func (c *Client) targetingCategoryList(ctx context.Context, searchType, query string) (map[string]any, error) {
	q := url.Values{}
	q.Set("type", "adTargetingCategory")
	q.Set("class", classForCategory(searchType))
	q.Set("limit", "500")

	var raw map[string]any
	if err := c.Get(ctx, "search", q, &raw); err != nil {
		return nil, err
	}

	// Filter client-side by query against name (case-insensitive substring)
	if query != "" {
		if data, ok := raw["data"].([]any); ok {
			filtered := make([]any, 0, len(data))
			for _, item := range data {
				if m, ok := item.(map[string]any); ok {
					if name, _ := m["name"].(string); containsFold(name, query) {
						filtered = append(filtered, item)
					}
				}
			}
			raw["data"] = filtered
		}
	}
	return raw, nil
}

// EstimateAudience hits /act_{id}/delivery_estimate to size a targeting spec.
// targeting is a Graph-shaped spec (geo_locations, age_min, age_max, interests, behaviors, ...).
func (c *Client) EstimateAudience(ctx context.Context, accountID string, targeting map[string]any, optimizationGoal string) (map[string]any, error) {
	q := url.Values{}
	tj, err := json.Marshal(targeting)
	if err != nil {
		return nil, fmt.Errorf("marshal targeting: %w", err)
	}
	q.Set("targeting_spec", string(tj))
	if optimizationGoal != "" {
		q.Set("optimization_goal", optimizationGoal)
	}

	var raw map[string]any
	err = c.Get(ctx, fmt.Sprintf("%s/delivery_estimate", accountPath(accountID)), q, &raw)
	return raw, err
}

// UpdateAdSetTargeting replaces the targeting spec on an ad set.
// Graph API targeting writes are replace-not-merge, so callers should fetch current,
// modify, and pass the full spec back.
func (c *Client) UpdateAdSetTargeting(ctx context.Context, adsetID string, targeting map[string]any) (map[string]any, error) {
	return c.PostJSONFieldsResult(ctx, adsetID, map[string]any{"targeting": targeting})
}

// ConvenientSearchType maps our friendly tool-level names onto Meta's actual API types.
func ConvenientSearchType(t string) string {
	switch t {
	case "interests":
		return "adinterest"
	case "geolocation", "geo", "locations":
		return "adgeolocation"
	case "work_employers":
		return "adworkemployer"
	case "work_positions":
		return "adworkposition"
	case "education_schools":
		return "adeducationschool"
	case "education_majors":
		return "adeducationmajor"
	case "locale":
		return "adlocale"
	}
	return t // pass through unknown values
}

func isCategoryListing(t string) bool {
	switch t {
	case "behaviors", "life_events", "income", "industries":
		return true
	}
	return false
}

func classForCategory(t string) string {
	switch t {
	case "behaviors":
		return "behaviors"
	case "life_events":
		return "life_events"
	case "income":
		return "income"
	case "industries":
		return "industries"
	}
	return ""
}

func containsFold(s, sub string) bool {
	// simple case-insensitive contains without importing strings.EqualFold per char
	ls, lsub := lower(s), lower(sub)
	return indexOf(ls, lsub) >= 0
}

func lower(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 32
		}
	}
	return string(b)
}

func indexOf(s, sub string) int {
	if len(sub) == 0 {
		return 0
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
