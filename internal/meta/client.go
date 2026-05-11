// Package meta is a thin client for the Meta (Facebook) Graph Marketing API.
// It handles token auth, versioning, request marshaling, and error parsing.
// Everything is plain net/http — no SDK dependency.
package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client talks to graph.facebook.com on behalf of a single ad-account user.
type Client struct {
	Token      string        // Long-lived user or system-user access token
	Version    string        // e.g. "v22.0" — without trailing slash
	HTTP       *http.Client
	BaseURL    string        // override for testing; defaults to https://graph.facebook.com
}

// NewClient builds a client with sane defaults. Token + Version are required.
func NewClient(token, version string) *Client {
	if version == "" {
		version = "v22.0"
	}
	return &Client{
		Token:   token,
		Version: version,
		HTTP:    &http.Client{Timeout: 60 * time.Second},
		BaseURL: "https://graph.facebook.com",
	}
}

// metaError mirrors the {"error":{...}} envelope Graph API returns on failure.
type metaError struct {
	Error struct {
		Message      string `json:"message"`
		Type         string `json:"type"`
		Code         int    `json:"code"`
		ErrorSubcode int    `json:"error_subcode"`
		FBTraceID    string `json:"fbtrace_id"`
	} `json:"error"`
}

// Get performs an authenticated GET. Query params (excluding access_token) go in q.
// Response is unmarshaled into out (which can be any pointer or a map[string]any).
func (c *Client) Get(ctx context.Context, path string, q url.Values, out any) error {
	if q == nil {
		q = url.Values{}
	}
	q.Set("access_token", c.Token)
	endpoint := fmt.Sprintf("%s/%s/%s?%s", c.BaseURL, c.Version, strings.TrimPrefix(path, "/"), q.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	return c.do(req, out)
}

// Post performs an authenticated POST. Form body is application/x-www-form-urlencoded,
// which is what Graph API expects for ads management writes.
func (c *Client) Post(ctx context.Context, path string, form url.Values, out any) error {
	if form == nil {
		form = url.Values{}
	}
	form.Set("access_token", c.Token)
	endpoint := fmt.Sprintf("%s/%s/%s", c.BaseURL, c.Version, strings.TrimPrefix(path, "/"))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(req, out)
}

// PostJSON is like Post but for endpoints that take JSON values (e.g. nested targeting specs).
// Graph API accepts JSON in field values when wrapped as form params — this helper
// JSON-encodes the value of each form field for you.
func (c *Client) PostJSONFields(ctx context.Context, path string, fields map[string]any, out any) error {
	form := url.Values{}
	for k, v := range fields {
		switch t := v.(type) {
		case string:
			form.Set(k, t)
		default:
			b, err := json.Marshal(v)
			if err != nil {
				return fmt.Errorf("marshal %s: %w", k, err)
			}
			form.Set(k, string(b))
		}
	}
	return c.Post(ctx, path, form, out)
}

func (c *Client) do(req *http.Request, out any) error {
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	// Try error parse on non-2xx
	if resp.StatusCode >= 400 {
		var me metaError
		if json.Unmarshal(body, &me) == nil && me.Error.Message != "" {
			return fmt.Errorf("meta api %d (%s, code=%d): %s [trace %s]",
				resp.StatusCode, me.Error.Type, me.Error.Code, me.Error.Message, me.Error.FBTraceID)
		}
		return fmt.Errorf("meta api %d: %s", resp.StatusCode, truncate(string(body), 400))
	}

	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode response: %w (body: %s)", err, truncate(string(body), 200))
	}
	return nil
}

// Paginate walks the cursor pagination of a list endpoint up to maxPages.
// out must be a *[]T; we append every page's "data" into it.
func (c *Client) Paginate(ctx context.Context, path string, q url.Values, maxPages int, out any) error {
	type page struct {
		Data   json.RawMessage `json:"data"`
		Paging struct {
			Next string `json:"next"`
		} `json:"paging"`
	}

	first := true
	nextURL := ""
	for i := 0; i < maxPages; i++ {
		var p page
		if first {
			if err := c.Get(ctx, path, q, &p); err != nil {
				return err
			}
			first = false
		} else {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, nextURL, nil)
			if err != nil {
				return err
			}
			if err := c.do(req, &p); err != nil {
				return err
			}
		}

		// Append page data into the out slice
		if err := appendRaw(out, p.Data); err != nil {
			return err
		}

		if p.Paging.Next == "" {
			return nil
		}
		nextURL = p.Paging.Next
	}
	return nil
}

// appendRaw decodes a JSON array (raw) and appends each item to *[]T pointed to by dst.
// We use json.RawMessage to defer typing — this lets Paginate be generic without generics-at-runtime.
func appendRaw(dst any, raw json.RawMessage) error {
	// Decode the raw page into a temp slice of the same element type as dst.
	// Simplest approach: unmarshal raw into a parallel slice and append using reflect.
	// To avoid reflect, callers can pass *[]map[string]any (which we do everywhere).
	switch s := dst.(type) {
	case *[]map[string]any:
		var items []map[string]any
		if err := json.Unmarshal(raw, &items); err != nil {
			return err
		}
		*s = append(*s, items...)
		return nil
	default:
		return fmt.Errorf("unsupported pagination dst type %T (expected *[]map[string]any)", dst)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// JSONString is a helper for tool handlers that want to return raw JSON content.
func JSONString(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprintf("error encoding result: %v", err)
	}
	return string(b)
}

// ParseFields normalizes a comma-separated string or string slice into a Graph API fields param.
func ParseFields(v any, defaults string) string {
	switch t := v.(type) {
	case nil:
		return defaults
	case string:
		if t == "" {
			return defaults
		}
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, p := range t {
			if s, ok := p.(string); ok {
				parts = append(parts, s)
			}
		}
		if len(parts) == 0 {
			return defaults
		}
		return strings.Join(parts, ",")
	}
	return defaults
}

// Ensure bytes is referenced (avoids accidental unused-import on edits).
var _ = bytes.NewReader
