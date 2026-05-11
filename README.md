# Stayntouch CLI

**The Stayntouch CLI nobody else built — full Connect API surface plus a local SQLite mirror, OAuth2 cache, and front-desk, revenue, and night-audit commands the spec doesn't expose.**

Stayntouch ships a 152-endpoint Connect API but no CLI, no SDK, and onboarding is gated by NDA. This CLI generates typed agent-native commands for every endpoint, caches OAuth2 tokens with auto-refresh, mirrors reservations/rates/restrictions into local SQLite with FTS5, and adds compound commands like `desk blocked-arrivals`, `rates push --dry-run`, `audit reconcile`, and `analytics kpi` that no API call can answer alone.

Printed by [@PiersThackray](https://github.com/PiersThackray) (DigiGrowthAgency).

## Install

The recommended path installs both the `stayntouch-pp-cli` binary and the `pp-stayntouch` agent skill in one shot:

```bash
npx -y @mvanhorn/printing-press install stayntouch
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press install stayntouch --cli-only
```


### Without Node

The generated install path is category-agnostic until this CLI is published. If `npx` is not available before publish, install Node or use the category-specific Go fallback from the public-library entry after publish.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/stayntouch-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-stayntouch --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-stayntouch --force
```

## Install for OpenClaw

Tell your OpenClaw agent (copy this):

```
Install the pp-stayntouch skill from https://github.com/mvanhorn/printing-press-library/tree/main/cli-skills/pp-stayntouch. The skill defines how its required CLI can be installed.
```

## Authentication

OAuth2 with two flows: `auth login --client-id --client-secret` for client-credentials (server-to-server), or `auth login --interactive` for authorization-code (opens a browser, runs a local callback). Tokens are cached at `~/.config/stayntouch-pp-cli/token.json` with auto-refresh on 401. Run `auth logout` to revoke. Multi-property setups can use `--profile <name>` to switch credential sets.

## Quick Start

```bash
# Mint and cache an OAuth2 token. Without credentials Stayntouch needs an NDA to issue, contact your account manager.
stayntouch-pp-cli auth login --client-id $STAYNTOUCH_CONNECT_CLIENT_ID --client-secret $STAYNTOUCH_CONNECT_CLIENT_SECRET


# Verify auth, API reachability, and local store.
stayntouch-pp-cli doctor


# Populate the local SQLite mirror so transcendence commands have data to query.
stayntouch-pp-cli sync --resources reservations,rooms,rates,rate_amounts,restrictions


# First useful query: arrivals today whose room isn't inspected yet.
stayntouch-pp-cli desk blocked-arrivals --json


# Run the night-audit exception report for today's business date.
stayntouch-pp-cli audit reconcile --date $(date +%Y-%m-%d) --json

```

## Unique Features

These capabilities aren't available in any other tool for this API.

### Front-desk operations
- **`desk blocked-arrivals`** — List today's arrivals whose assigned room is not yet inspected. Exits non-zero if any.

  _Use this from a 6am cron or shift-handoff prompt — exit code 0/non-zero is the ops signal._

  ```bash
  stayntouch-pp-cli desk blocked-arrivals --json
  ```

### Revenue management
- **`rates push`** — Push rate amounts from a CSV; --dry-run prints diff against current values (changed / no-op / new) without writing.

  _Always run --dry-run first when pushing rates from automation — prevents the 'I overwrote BAR' mistake._

  ```bash
  stayntouch-pp-cli rates push --from-csv rates.csv --dry-run --json
  ```
- **`restrictions effective`** — For a given date and rate, walks the 5 restriction scopes (house, rate-type, rate, room-type, room-rate) and returns the winning rule plus its source scope.

  _Use this when a date appears closed but you didn't close it — finds the higher-scope rule overriding your rate-level open._

  ```bash
  stayntouch-pp-cli restrictions effective --date 2026-07-04 --rate-id BAR --json
  ```
- **`rates calendar`** — Pivot rate amounts into a date x rate-plan matrix for an ANSI table or JSON matrix.

  _Sanity-check what you actually pushed — anomalies jump out of the grid._

  ```bash
  stayntouch-pp-cli rates calendar --rate-id BAR --from 2026-07-01 --to 2026-07-31 --json
  ```

### Night audit
- **`audit reconcile`** — Cross-table exception report: no-shows, in-house with no room charge, comp without comment, payment/folio mismatches. Exits non-zero on any exception.

  _Run nightly at 2am — non-zero exit means a folio needs attention before close._

  ```bash
  stayntouch-pp-cli audit reconcile --date 2026-05-11 --json
  ```
- **`bills stale`** — List folios for reservations checked out more than N hours ago with non-zero balance. Exits non-zero on count > 0.

  _Run as a nightly cron — non-zero exit means accounting needs to chase._

  ```bash
  stayntouch-pp-cli bills stale --hours 24 --json
  ```

### Integration plumbing
- **`reservations changed`** — Emit reservations modified since the last cursor as JSONL, advancing the cursor on success. Designed to backfill missed webhook events.

  _Wire this into a 1-min cron behind your webhook receiver — turns Stayntouch's webhook drops into a self-healing change feed._

  ```bash
  stayntouch-pp-cli reservations changed --since 1h --cursor webhook-backfill --json
  ```

### Analytics
- **`analytics kpi`** — Compute nightly occupancy, ADR, and RevPAR from local reservations and bills as a CSV or JSON time series.

  _Use as the data layer for any cross-property dashboard or rate-strategy backtest._

  ```bash
  stayntouch-pp-cli analytics kpi --from 2026-04-01 --to 2026-04-30 --json --select date,occupancy,adr,revpar
  ```

## Usage

Run `stayntouch-pp-cli --help` for the full command reference and flag list.

## Commands

### accounts

Manage accounts

- **`stayntouch-pp-cli accounts get`** - Returns a paginated list of accounts filtered by the input parameters. Accounts for requested hotel is returned.
- **`stayntouch-pp-cli accounts get-by-id`** - Show Account by its identifier.
- **`stayntouch-pp-cli accounts post`** - Create a new Company/Travel Agent Account for the provided Hotel
- **`stayntouch-pp-cli accounts put-by-id`** - Update the Account by its identifier

### addons

Manage addons

- **`stayntouch-pp-cli addons get`** - Returns a paginated list of addons filtered by the input parameters. Addons for requested hotel is returned.
- **`stayntouch-pp-cli addons get-by-id`** - Show the details of a addon by its identifier.
- **`stayntouch-pp-cli addons get-translations`** - Returns a paginated list of addon translations in selected guest languages filtered by the input parameter(s).
- **`stayntouch-pp-cli addons post`** - Create Addon for the provided hotel
- **`stayntouch-pp-cli addons put-by-id`** - Update addon by its identifier.

### bills

Manage bills

- **`stayntouch-pp-cli bills get-direct`** - Returns a paginated list of direct bills filtered by the input parameters.
- **`stayntouch-pp-cli bills get-invoices-per-day`** - Returns a list of summarized direct debit invoices per past date
- **`stayntouch-pp-cli bills get-revenue`** - Returns a list of revenue posted for a given date, grouped by charge code.

### cancellation-policies

Manage cancellation policies

- **`stayntouch-pp-cli cancellation-policies get-translations`** - Returns a paginated list of cancellation policy translations in selected guest languages filtered by the input parameter(s).

### charge-codes

Manage charge codes

- **`stayntouch-pp-cli charge-codes get-translations`** - Returns a paginated list of charge code translations in selected guest languages filtered by the input parameter(s).

### deposit-policies

Manage deposit policies

- **`stayntouch-pp-cli deposit-policies get-translations`** - Returns a paginated list of deposit policy translations in selected guest languages filtered by the input parameter(s).

### groups

Manage groups

- **`stayntouch-pp-cli groups get`** - Returns a paginated list of groups filtered by the input parameters. Groups for requested hotel is returned.
- **`stayntouch-pp-cli groups get-by-id`** - Show Group by its identifier.
- **`stayntouch-pp-cli groups post`** - Create a new Group for the provided Hotel
- **`stayntouch-pp-cli groups put-by-id`** - Update the Group by its identifier

### guests

Manage guests

- **`stayntouch-pp-cli guests get`** - Returns a paginated list of guest details filtered by the input parameters.
- **`stayntouch-pp-cli guests get-by-id`** - Show the details of a guest by its identifier.
- **`stayntouch-pp-cli guests post`** - Create guest details for the hotel chain.
- **`stayntouch-pp-cli guests put-by-id`** - Update the details of a guest by its identifier.

### hotels

Manage hotels

- **`stayntouch-pp-cli hotels get`** - Returns a paginated list of hotels filtered by the input parameters.
- **`stayntouch-pp-cli hotels get-by-id`** - Show the details of a hotel by its identifier.

### hourly-reservations

Manage hourly reservations

- **`stayntouch-pp-cli hourly-reservations post`** - Create hourly reservation for the provided hotel

### inventories

Manage inventories

- **`stayntouch-pp-cli inventories get`** - Returns a list of inventories filtered by the input parameters. Inventories for requested hotel and room type is returned..
- **`stayntouch-pp-cli inventories post-sell-limits`** - Create sell limits for the hotel.

### memberships

Manage memberships


### oauth

Manage oauth

- **`stayntouch-pp-cli oauth get-authorize`** - Link used to authenticate and authorize the application. The authorization code and state will be sent to the redirect_uri upon authorization. The redirect_uri must be over HTTPS and accept the url parameter "code" and "state" (if the state is in the request).
- **`stayntouch-pp-cli oauth post-revoke`** - Revoke an access token.
- **`stayntouch-pp-cli oauth post-token`** - Retreive an access token using the authorization code or client credentials flow. Also supports getting a new access token from a refresh token.

### posting-accounts

Manage posting accounts

- **`stayntouch-pp-cli posting-accounts get`** - Returns a paginated list of posting accounts filtered by the input parameters. Posting Accounts for requested hotel is returned.
- **`stayntouch-pp-cli posting-accounts get-by-id`** - Show the details of a posting account by its identifier.
- **`stayntouch-pp-cli posting-accounts post`** - Create Posting Account for the provided hotel

### rates

Manage rates

- **`stayntouch-pp-cli rates get-by-id`** - Show the details of a rate by its identifier.
- **`stayntouch-pp-cli rates get-translations`** - Returns a paginated list of rate translations in selected guest languages filtered by the input parameter(s).
- **`stayntouch-pp-cli rates post`** - Create a new Rate for the provided Hotel
- **`stayntouch-pp-cli rates put-by-id`** - Update a Rate for the provided Hotel

### reservations

Manage reservations

- **`stayntouch-pp-cli reservations get`** - Returns a paginated list of reservations filtered by the input parameters. Reservations for all hotels in the authorized chain are returned.
- **`stayntouch-pp-cli reservations get-by-id`** - Show the details of a reservation by its identifier.
- **`stayntouch-pp-cli reservations get-checked-in`** - Returns a paginated list of checked-in reservations filtered by the input parameters. Reservations for all hotels in the authorized chain are returned.
- **`stayntouch-pp-cli reservations get-due-in`** - Returns a paginated list of due-in reservations filtered by the input parameters. Reservations for all hotels in the authorized chain are returned.
- **`stayntouch-pp-cli reservations get-summary`** - Returns a paginated list of reservation summary filtered by the input parameters. This will the smaller version of GET /reservations API.
- **`stayntouch-pp-cli reservations post`** - Create reservation for the provided hotel
- **`stayntouch-pp-cli reservations put-by-id`** - Update reservation by its identifier

### restrictions

Manage restrictions

- **`stayntouch-pp-cli restrictions delete-house`** - Delete restrictions for the hotel on the House level
- **`stayntouch-pp-cli restrictions delete-rate`** - Delete restrictions for the hotel on the Rate level
- **`stayntouch-pp-cli restrictions delete-rate-type`** - Delete restrictions for the hotel on the Rate type level
- **`stayntouch-pp-cli restrictions delete-room-rate`** - Delete restrictions for the hotel on the Room Rate level
- **`stayntouch-pp-cli restrictions delete-room-type`** - Delete restrictions for the hotel on the Room type level
- **`stayntouch-pp-cli restrictions get-house`** - Returns a list of house restrictions filtered by the input parameters.
- **`stayntouch-pp-cli restrictions get-rate`** - Returns a list of rate level restrictions filtered by the input parameters.
- **`stayntouch-pp-cli restrictions get-rate-type`** - Returns a list of rate type restrictions filtered by the input parameters.
- **`stayntouch-pp-cli restrictions get-room-rate`** - Returns a list of room rate restrictions filtered by the input parameters.
- **`stayntouch-pp-cli restrictions get-room-type`** - Returns a list of room type restrictions filtered by the input parameters.
- **`stayntouch-pp-cli restrictions post-house`** - Create restrictions for the hotel on the House level
- **`stayntouch-pp-cli restrictions post-rate`** - Create restrictions for the hotel on the Rate level
- **`stayntouch-pp-cli restrictions post-rate-type`** - Create restrictions for the hotel on the Rate type level
- **`stayntouch-pp-cli restrictions post-room-rate`** - Update restrictions for the hotel on the Room Rate level
- **`stayntouch-pp-cli restrictions post-room-type`** - Create restrictions for the hotel on the Room type level

### room-types

Manage room types

- **`stayntouch-pp-cli room-types get-by-id`** - Show the details of a room type by its identifier.
- **`stayntouch-pp-cli room-types get-translations`** - Returns a paginated list of room type translations in selected guest languages filtered by the input parameter(s).

### rooms

Manage rooms

- **`stayntouch-pp-cli rooms get`** - Returns a paginated list of rooms filtered by the input parameters. Rooms of requested hotel is returned.
- **`stayntouch-pp-cli rooms get-by-id`** - Show the details of a room by its identifier.


## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
stayntouch-pp-cli accounts get --hotel-id 550e8400-e29b-41d4-a716-446655440000

# JSON for scripting and agents
stayntouch-pp-cli accounts get --hotel-id 550e8400-e29b-41d4-a716-446655440000 --json

# Filter to specific fields
stayntouch-pp-cli accounts get --hotel-id 550e8400-e29b-41d4-a716-446655440000 --json --select id,name,status

# Dry run — show the request without sending
stayntouch-pp-cli accounts get --hotel-id 550e8400-e29b-41d4-a716-446655440000 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
stayntouch-pp-cli accounts get --hotel-id 550e8400-e29b-41d4-a716-446655440000 --agent
```

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select id,name` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries and `--ignore-missing` to delete retries when a no-op success is acceptable
- **Confirmable** - `--yes` for explicit confirmation of destructive actions
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `7` rate limited, `10` config error.

## Use with Claude Code

Install the focused skill — it auto-installs the CLI on first invocation:

```bash
npx skills add mvanhorn/printing-press-library/cli-skills/pp-stayntouch -g
```

Then invoke `/pp-stayntouch <query>` in Claude Code. The skill is the most efficient path — Claude Code drives the CLI directly without an MCP server in the middle.

<details>
<summary>Use as an MCP server in Claude Code (advanced)</summary>

If you'd rather register this CLI as an MCP server in Claude Code, install the MCP binary first:


Install the MCP binary from this CLI's published public-library entry or pre-built release.

Then register it:

```bash
claude mcp add stayntouch stayntouch-pp-mcp -e STAYNTOUCH_CONNECT_CLIENT_ID=<your-token>
```

</details>

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/stayntouch-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `STAYNTOUCH_CONNECT_CLIENT_ID` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


Install the MCP binary from this CLI's published public-library entry or pre-built release.

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "stayntouch": {
      "command": "stayntouch-pp-mcp",
      "env": {
        "STAYNTOUCH_CONNECT_CLIENT_ID": "<your-key>"
      }
    }
  }
}
```

</details>

## Health Check

```bash
stayntouch-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Config file: `~/.config/stayntouch-connect-pp-cli/config.toml`

Static request headers can be configured under `headers`; per-command header overrides take precedence.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `STAYNTOUCH_CONNECT_CLIENT_ID` | auth_flow_input | Yes |  |
| `STAYNTOUCH_CONNECT_CLIENT_SECRET` | auth_flow_input | Yes | Set during initial auth setup. |

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `stayntouch-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $STAYNTOUCH_CONNECT_CLIENT_ID`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific

- **401 from any command** — Run `stayntouch-pp-cli doctor` — checks token freshness, clock skew, and the API-Version header. Re-mint with `auth login` if the cached token is stale and the refresh token has expired.
- **`audit reconcile` reports exceptions for reservations that were just modified** — Sync first: `sync --resources reservations,transactions,bills`. Reconciliation is local-only; if the mirror is stale the exceptions will be too.
- **Sandbox returns 403 even with valid creds** — Stayntouch sandbox requires NDA + go-live confirmation per their Connected API onboarding wiki. Contact your Stayntouch integrations contact.
- **`rates push` complains about unknown rate IDs** — Pull the rate plan map first: `hotels reference dump --hotel-id <id>` — your CSV must use rate IDs from that dump, not display names.

---

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**omniboost/go-stayntouch**](https://github.com/omniboost/go-stayntouch) — Go
- [**jpawek/hotel_dash**](https://github.com/jpawek/hotel_dash) — JavaScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
