package mcp

import (
	"context"
	"fmt"
	"time"

	"github.com/shaki/sheli-mcp/internal/meta"
)

// RegisterMetaTools registers the full Meta toolset on the server.
// ctx is the parent context — each tool call gets a derived ctx with timeout.
func RegisterMetaTools(s *Server, client *meta.Client) {
	register := func(t *Tool) { s.Register(t) }

	// -- list_ad_accounts --------------------------------------------------
	register(&Tool{
		Name:        "list_ad_accounts",
		Description: "List Meta ad accounts the configured access token can manage. Start here — every other tool needs an account_id from this list.",
		InputSchema: schema(map[string]any{}, nil),
		Handler: func(args map[string]any) (string, error) {
			ctx, cancel := timeoutCtx()
			defer cancel()
			accounts, err := client.ListAdAccounts(ctx)
			if err != nil {
				return "", err
			}
			return meta.JSONString(map[string]any{
				"count":    len(accounts),
				"accounts": accounts,
			}), nil
		},
	})

	// -- list_campaigns ----------------------------------------------------
	register(&Tool{
		Name:        "list_campaigns",
		Description: "List campaigns for an ad account. Returns id, name, status, budget, objective. Use status_filter=[\"ACTIVE\"] to skip paused/archived clutter.",
		InputSchema: schema(map[string]any{
			"account_id":    propString("Ad account id, e.g. 1476568949290179 (without 'act_' prefix)"),
			"status_filter": propStringArray("Optional. Filter by effective_status: ACTIVE, PAUSED, ARCHIVED, DELETED, IN_PROCESS, WITH_ISSUES."),
		}, []string{"account_id"}),
		Handler: func(args map[string]any) (string, error) {
			ctx, cancel := timeoutCtx()
			defer cancel()
			rows, err := client.ListCampaigns(ctx, StringArg(args, "account_id", ""), SliceArg(args, "status_filter"))
			if err != nil {
				return "", err
			}
			return meta.JSONString(map[string]any{"count": len(rows), "campaigns": rows}), nil
		},
	})

	// -- list_adsets -------------------------------------------------------
	register(&Tool{
		Name:        "list_adsets",
		Description: "List ad sets — either all for an account, or scoped to a single campaign_id. Returns targeting, budget, optimization goal.",
		InputSchema: schema(map[string]any{
			"account_id":    propString("Ad account id"),
			"campaign_id":   propString("Optional: scope to one campaign"),
			"status_filter": propStringArray("Optional effective_status filter"),
		}, []string{"account_id"}),
		Handler: func(args map[string]any) (string, error) {
			ctx, cancel := timeoutCtx()
			defer cancel()
			rows, err := client.ListAdSets(ctx,
				StringArg(args, "account_id", ""),
				StringArg(args, "campaign_id", ""),
				SliceArg(args, "status_filter"),
			)
			if err != nil {
				return "", err
			}
			return meta.JSONString(map[string]any{"count": len(rows), "adsets": rows}), nil
		},
	})

	// -- list_ads ----------------------------------------------------------
	register(&Tool{
		Name:        "list_ads",
		Description: "List ads in an account, campaign, or ad set. Returns the creative reference (object_story_id) for each ad.",
		InputSchema: schema(map[string]any{
			"account_id":    propString("Ad account id"),
			"campaign_id":   propString("Optional: scope to one campaign"),
			"adset_id":      propString("Optional: scope to one ad set"),
			"status_filter": propStringArray("Optional effective_status filter"),
		}, []string{"account_id"}),
		Handler: func(args map[string]any) (string, error) {
			ctx, cancel := timeoutCtx()
			defer cancel()
			rows, err := client.ListAds(ctx,
				StringArg(args, "account_id", ""),
				StringArg(args, "campaign_id", ""),
				StringArg(args, "adset_id", ""),
				SliceArg(args, "status_filter"),
			)
			if err != nil {
				return "", err
			}
			return meta.JSONString(map[string]any{"count": len(rows), "ads": rows}), nil
		},
	})

	// -- get_performance ---------------------------------------------------
	register(&Tool{
		Name: "get_performance",
		Description: "Fetch insights for an account/campaign/adset/ad. " +
			"level controls aggregation. date_preset is one of: today, yesterday, this_month, last_month, last_7d, last_14d, last_30d, last_90d, maximum. " +
			"For a custom range, pass since + until (YYYY-MM-DD).",
		InputSchema: schema(map[string]any{
			"entity_id":   propString("Entity id — act_{accountId}, campaign_id, adset_id, or ad_id"),
			"level":       propEnum("Aggregation level", []string{"account", "campaign", "adset", "ad"}),
			"date_preset": propString("e.g. last_7d, last_30d, last_90d"),
			"since":       propString("YYYY-MM-DD (with until)"),
			"until":       propString("YYYY-MM-DD (with since)"),
			"fields":      propString("Optional Graph API fields override"),
			"breakdowns":  propString("Optional, e.g. age,gender or publisher_platform"),
			"filtering":   propString("Optional raw JSON array filter, e.g. [{\"field\":\"campaign.id\",\"operator\":\"EQUAL\",\"value\":\"123\"}]"),
		}, []string{"entity_id"}),
		Handler: func(args map[string]any) (string, error) {
			ctx, cancel := timeoutCtx()
			defer cancel()
			rows, err := client.Insights(ctx, meta.InsightsParams{
				EntityID:   StringArg(args, "entity_id", ""),
				Level:      StringArg(args, "level", ""),
				DatePreset: StringArg(args, "date_preset", ""),
				Since:      StringArg(args, "since", ""),
				Until:      StringArg(args, "until", ""),
				Fields:     StringArg(args, "fields", ""),
				Breakdowns: StringArg(args, "breakdowns", ""),
				Filtering:  StringArg(args, "filtering", ""),
			})
			if err != nil {
				return "", err
			}
			return meta.JSONString(map[string]any{"rows": len(rows), "data": rows}), nil
		},
	})

	// -- get_timeseries ----------------------------------------------------
	register(&Tool{
		Name:        "get_timeseries",
		Description: "Daily breakdown of insights — one row per day. Same params as get_performance but adds time_increment=1 automatically. Use for trend analysis.",
		InputSchema: schema(map[string]any{
			"entity_id":   propString("Entity id"),
			"level":       propEnum("Aggregation level", []string{"account", "campaign", "adset", "ad"}),
			"date_preset": propString("e.g. last_30d"),
			"since":       propString("YYYY-MM-DD"),
			"until":       propString("YYYY-MM-DD"),
			"fields":      propString("Optional fields override"),
		}, []string{"entity_id"}),
		Handler: func(args map[string]any) (string, error) {
			ctx, cancel := timeoutCtx()
			defer cancel()
			rows, err := client.Insights(ctx, meta.InsightsParams{
				EntityID:      StringArg(args, "entity_id", ""),
				Level:         StringArg(args, "level", ""),
				DatePreset:    StringArg(args, "date_preset", ""),
				Since:         StringArg(args, "since", ""),
				Until:         StringArg(args, "until", ""),
				Fields:        StringArg(args, "fields", ""),
				TimeIncrement: "1",
			})
			if err != nil {
				return "", err
			}
			return meta.JSONString(map[string]any{"days": len(rows), "data": rows}), nil
		},
	})

	// -- search_targeting --------------------------------------------------
	register(&Tool{
		Name: "search_targeting",
		Description: "Find Meta targeting option IDs. " +
			"search_type='interests' for free-text interest search (e.g. 'streetwear'). " +
			"'geolocation' for cities/regions/countries. " +
			"'behaviors', 'life_events', 'income', 'industries' list the full taxonomy (filtered by query if provided). " +
			"Returns name + id pairs you pass to update_adset_targeting.",
		InputSchema: schema(map[string]any{
			"search_type": propEnum("What to search", []string{"interests", "geolocation", "behaviors", "life_events", "income", "industries", "work_employers", "work_positions", "education_schools", "education_majors", "locale"}),
			"query":       propString("Keyword to search"),
			"location_types": propStringArray("Only for geolocation: filter by country, region, city, zip, geo_market"),
		}, []string{"search_type", "query"}),
		Handler: func(args map[string]any) (string, error) {
			ctx, cancel := timeoutCtx()
			defer cancel()
			raw, err := client.SearchTargeting(ctx,
				StringArg(args, "search_type", ""),
				StringArg(args, "query", ""),
				SliceArg(args, "location_types"),
			)
			if err != nil {
				return "", err
			}
			return meta.JSONString(raw), nil
		},
	})

	// -- estimate_audience_size --------------------------------------------
	register(&Tool{
		Name: "estimate_audience_size",
		Description: "Estimate reach for a targeting spec without creating anything. " +
			"Pass a Graph-shaped targeting object (geo_locations, age_min, age_max, genders, interests, behaviors). " +
			"Returns estimated MAU range from Meta's delivery_estimate endpoint.",
		InputSchema: schema(map[string]any{
			"account_id":        propString("Ad account id"),
			"targeting":         propObject("Targeting spec (Graph shape)"),
			"optimization_goal": propString("Optional, e.g. REACH, IMPRESSIONS, CONVERSATIONS"),
		}, []string{"account_id", "targeting"}),
		Handler: func(args map[string]any) (string, error) {
			ctx, cancel := timeoutCtx()
			defer cancel()
			raw, err := client.EstimateAudience(ctx,
				StringArg(args, "account_id", ""),
				MapArg(args, "targeting"),
				StringArg(args, "optimization_goal", ""),
			)
			if err != nil {
				return "", err
			}
			return meta.JSONString(raw), nil
		},
	})

	// -- update_adset_targeting --------------------------------------------
	register(&Tool{
		Name: "update_adset_targeting",
		Description: "Replace an ad set's targeting spec. " +
			"WARNING: writes are REPLACE, not merge — always fetch current with list_adsets, modify, then post the full spec back. " +
			"Use estimate_audience_size first to sanity-check reach.",
		InputSchema: schema(map[string]any{
			"adset_id":  propString("Ad set id"),
			"targeting": propObject("Full targeting spec"),
		}, []string{"adset_id", "targeting"}),
		Handler: func(args map[string]any) (string, error) {
			ctx, cancel := timeoutCtx()
			defer cancel()
			raw, err := client.UpdateAdSetTargeting(ctx,
				StringArg(args, "adset_id", ""),
				MapArg(args, "targeting"),
			)
			if err != nil {
				return "", err
			}
			return meta.JSONString(raw), nil
		},
	})

	// -- change_entity_status ----------------------------------------------
	register(&Tool{
		Name:        "change_entity_status",
		Description: "Pause or resume a campaign, ad set, or ad. Status must be ACTIVE or PAUSED. Reversible.",
		InputSchema: schema(map[string]any{
			"entity_id": propString("Campaign/adset/ad id"),
			"status":    propEnum("Target status", []string{"ACTIVE", "PAUSED"}),
		}, []string{"entity_id", "status"}),
		Handler: func(args map[string]any) (string, error) {
			ctx, cancel := timeoutCtx()
			defer cancel()
			raw, err := client.ChangeEntityStatus(ctx,
				StringArg(args, "entity_id", ""),
				StringArg(args, "status", ""),
			)
			if err != nil {
				return "", err
			}
			return meta.JSONString(raw), nil
		},
	})

	// -- change_entity_budget ----------------------------------------------
	register(&Tool{
		Name: "change_entity_budget",
		Description: "Change daily or lifetime budget on a campaign or ad set. " +
			"Amount is in MINOR currency units (USD cents, BDT poisha). " +
			"Example: $5/day → daily_minor=500. Pass exactly one of daily_minor or lifetime_minor.",
		InputSchema: schema(map[string]any{
			"entity_id":      propString("Campaign or adset id"),
			"daily_minor":    propInt("Daily budget in minor currency units"),
			"lifetime_minor": propInt("Lifetime budget in minor currency units"),
		}, []string{"entity_id"}),
		Handler: func(args map[string]any) (string, error) {
			ctx, cancel := timeoutCtx()
			defer cancel()
			raw, err := client.ChangeEntityBudget(ctx,
				StringArg(args, "entity_id", ""),
				IntArg(args, "daily_minor", 0),
				IntArg(args, "lifetime_minor", 0),
			)
			if err != nil {
				return "", err
			}
			return meta.JSONString(raw), nil
		},
	})

	// -- update_entity (escape hatch) --------------------------------------
	register(&Tool{
		Name: "update_entity",
		Description: "Generic patch: set arbitrary fields on a campaign, ad set, or ad. " +
			"Use when no typed tool fits. Example fields: name, end_time, bid_amount, daily_budget. " +
			"Values are JSON-encoded automatically for nested types.",
		InputSchema: schema(map[string]any{
			"entity_id": propString("Entity id"),
			"fields":    propObject("Field/value patch object"),
		}, []string{"entity_id", "fields"}),
		Handler: func(args map[string]any) (string, error) {
			ctx, cancel := timeoutCtx()
			defer cancel()
			raw, err := client.UpdateEntity(ctx,
				StringArg(args, "entity_id", ""),
				MapArg(args, "fields"),
			)
			if err != nil {
				return "", err
			}
			return meta.JSONString(raw), nil
		},
	})
}

// timeoutCtx is a per-tool-call context. 90s is plenty for any single Graph call.
func timeoutCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 90*time.Second)
}

// --- JSON-Schema helper functions for tool input declarations ---

func schema(props map[string]any, required []string) map[string]any {
	s := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func propString(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func propInt(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func propEnum(desc string, values []string) map[string]any {
	v := make([]any, len(values))
	for i, s := range values {
		v[i] = s
	}
	return map[string]any{"type": "string", "description": desc, "enum": v}
}

func propStringArray(desc string) map[string]any {
	return map[string]any{
		"type":        "array",
		"description": desc,
		"items":       map[string]any{"type": "string"},
	}
}

func propObject(desc string) map[string]any {
	return map[string]any{
		"type":                 "object",
		"description":          desc,
		"additionalProperties": true,
	}
}

// Unused, but keeps fmt referenced if we add Println debug later.
var _ = fmt.Sprintf
