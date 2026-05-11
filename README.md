# sheli-mcp

A Model Context Protocol server that exposes Meta's Marketing API as tools any MCP-compatible AI agent (Claude, etc.) can use. Direct to Graph API, no third-party rate limits, single Go binary.

## What's in the box

12 MCP tools covering the Meta Marketing workflow:

| Tool | What it does |
|---|---|
| `list_ad_accounts` | Discover ad accounts your token can manage |
| `list_campaigns` | List campaigns with status, budget, objective |
| `list_adsets` | List ad sets (incl. full targeting spec) |
| `list_ads` | List ads with creative reference |
| `get_performance` | Insights at any level, any date range |
| `get_timeseries` | Daily breakdown for trend analysis |
| `search_targeting` | Find interest/behavior/geo IDs |
| `estimate_audience_size` | Preview reach before applying |
| `update_adset_targeting` | Apply new targeting spec |
| `change_entity_status` | Pause / resume campaign / adset / ad |
| `change_entity_budget` | Change daily or lifetime budget |
| `update_entity` | Generic field patch (escape hatch) |

## Architecture

Single Go binary. Zero external dependencies (only the Go standard library). Speaks MCP over HTTP using JSON-RPC 2.0 (Streamable HTTP transport — compatible with claude.ai custom connectors).

```
Claude (or any MCP client)
    │  POST /mcp  + Authorization: Bearer <MCP_AUTH_TOKEN>
    ▼
sheli-mcp on your VPS
    │  GET / POST graph.facebook.com/v22.0/...  + access_token
    ▼
Meta Graph Marketing API
```

The Meta access token lives in the server's env only — it never crosses the network to your AI agent.

## One-time Meta setup

1. **Create a Meta app** at https://developers.facebook.com → My Apps → Create App → choose `Business`.
2. **Add the Marketing API** product to the app.
3. **Get a long-lived access token** with these scopes:
   - `ads_management`
   - `ads_read`
   - `business_management`

   Fast path: Graph API Explorer → generate user token → exchange for 60-day token:
   ```
   GET https://graph.facebook.com/v22.0/oauth/access_token
       ?grant_type=fb_exchange_token
       &client_id=<APP_ID>
       &client_secret=<APP_SECRET>
       &fb_exchange_token=<SHORT_LIVED_TOKEN>
   ```

   Persistent path: Business Manager → Business Settings → Users → System Users → Add → Assign Asset (ad account) → Generate New Token. System User tokens don't expire.

4. **Add yourself as a tester or upgrade to Live mode** if your app is still in dev. For your own ad account, dev mode is fine.

## Build

If you want to rebuild from source on your dev machine:

```bash
git clone <your-repo> sheli-mcp
cd sheli-mcp
go build -o sheli-mcp .
```

Or for a stripped Linux binary you can scp to a VPS:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w" -o sheli-mcp-linux-amd64 .
```

A pre-built `sheli-mcp-linux-amd64` (~5.6 MB, statically linked) ships in `bin/`.

## Deploy on your RackNerd VPS

Assuming Ubuntu / Debian. SSH in as root (or a user with sudo).

### 1. Drop the binary in place

```bash
sudo useradd -r -s /usr/sbin/nologin sheli-mcp
sudo mkdir -p /opt/sheli-mcp
sudo cp sheli-mcp-linux-amd64 /opt/sheli-mcp/sheli-mcp
sudo chmod +x /opt/sheli-mcp/sheli-mcp
```

### 2. Configure env

```bash
sudo cp .env.example /opt/sheli-mcp/.env
sudo nano /opt/sheli-mcp/.env
# fill in META_ACCESS_TOKEN and MCP_AUTH_TOKEN
# generate a strong MCP_AUTH_TOKEN with:  openssl rand -base64 32

sudo chown -R sheli-mcp:sheli-mcp /opt/sheli-mcp
sudo chmod 600 /opt/sheli-mcp/.env       # secrets — restrict access
```

### 3. Install the systemd unit

```bash
sudo cp systemd/sheli-mcp.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now sheli-mcp
sudo systemctl status sheli-mcp           # should show active (running)
sudo journalctl -u sheli-mcp -f           # tail logs
```

Local smoke test:

```bash
curl http://localhost:8080/healthz        # → ok

curl -s -X POST http://localhost:8080/mcp \
  -H "Authorization: Bearer <your-MCP_AUTH_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"curl","version":"0"}}}' \
  | jq .
```

### 4. Put HTTPS in front

You **must** front this with HTTPS — claude.ai will only connect over TLS, and you don't want your bearer token traveling in plaintext anyway. Caddy is the simplest option (automatic Let's Encrypt). See `systemd/Caddyfile`.

```bash
# After installing Caddy and pointing your DNS (e.g. mcp.yourdomain.com → VPS IP)
sudo cp systemd/Caddyfile /etc/caddy/Caddyfile
sudo nano /etc/caddy/Caddyfile             # replace <your-domain>
sudo systemctl reload caddy
```

Caddy auto-issues a cert in ~30 seconds. Then `https://mcp.yourdomain.com/healthz` should return `ok`.

Open your firewall for 80 and 443 only — keep 8080 closed to the world (Caddy proxies to it on localhost).

```bash
sudo ufw allow 22/tcp        # ssh
sudo ufw allow 80/tcp        # http (Caddy needs for cert challenge)
sudo ufw allow 443/tcp       # https
sudo ufw enable
```

## Connect to Claude

In claude.ai → Settings → Connectors → Add custom integration:

- **Name:** sheli-mcp (or whatever)
- **URL:** `https://mcp.yourdomain.com/mcp`
- **Authentication:** Bearer token → paste your `MCP_AUTH_TOKEN`

Save. Claude will hit `initialize` then `tools/list`. You should see all 12 tools appear under the connector.

Other agents (Cursor, Windsurf, custom code): same protocol — point them at the same URL with the same bearer token.

## Tool usage examples

These mirror what we used in the analysis chat. The MCP client/agent calls these for you; you don't need to hit them by hand. But for debugging:

```bash
# Replace these in every example:
TOKEN=<your-MCP_AUTH_TOKEN>
URL=https://mcp.yourdomain.com/mcp

# list ad accounts
curl -s -X POST $URL -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_ad_accounts","arguments":{}}}'

# campaign-level performance, last 30 days
curl -s -X POST $URL -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_performance","arguments":{"entity_id":"act_1476568949290179","level":"campaign","date_preset":"last_30d"}}}'

# search for K-fashion related interests
curl -s -X POST $URL -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search_targeting","arguments":{"search_type":"interests","query":"Korean drama"}}}'

# pause a campaign
curl -s -X POST $URL -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"change_entity_status","arguments":{"entity_id":"52531943086986","status":"PAUSED"}}}'
```

## Extending it

Adding a new tool is one function in `internal/mcp/tools.go`:

```go
register(&Tool{
    Name:        "create_lookalike_audience",
    Description: "Create a 1-3% lookalike from a seed custom audience.",
    InputSchema: schema(map[string]any{
        "account_id":        propString("Ad account id"),
        "seed_audience_id":  propString("Source custom audience id"),
        "ratio":             propString("0.01–0.20 (1%–20%)"),
        "country":           propString("ISO country code, e.g. BD"),
    }, []string{"account_id", "seed_audience_id", "country"}),
    Handler: func(args map[string]any) (string, error) {
        // call client.CreateLookalike(...) — add the method in internal/meta/
        return "", nil
    },
})
```

Then add the Meta API method under `internal/meta/` — follow the pattern in `actions.go`. Rebuild, redeploy, restart. Claude picks up new tools on next session (or restart the connector).

## Operational notes

- **Token rotation:** if you used a 60-day user token, set a calendar reminder. System User tokens are forever — recommended for production.
- **Logs:** `journalctl -u sheli-mcp -f` to tail. Every MCP request is logged with method, path, status, latency.
- **Rate limits:** Meta's ads management rate limits are very generous (~50 calls/second/app for ads_management). You'll basically never hit them.
- **Graph API versioning:** Meta deprecates versions ~2 years after release. Bump `META_API_VERSION` in `.env` and restart when you upgrade.
- **Multi-account:** the token determines what accounts you can see. To support multiple business accounts, run multiple instances on different ports with different env files.

## Security checklist

- [ ] `.env` permissions are 600, owned by sheli-mcp user
- [ ] HTTPS-only (Caddy or nginx in front)
- [ ] Firewall closed on port 8080 (only 443 open externally)
- [ ] `MCP_AUTH_TOKEN` is random, ≥32 bytes, not reused anywhere else
- [ ] System User token instead of personal user token (for production)
- [ ] No tokens in git — `.env` is gitignored

## License

Yours. Use it however.
