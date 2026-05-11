---
name: pp-stayntouch
description: "The Stayntouch CLI nobody else built — full Connect API surface plus a local SQLite mirror, OAuth2 cache, and... Trigger phrases: `use stayntouch`, `run stayntouch-pp-cli`, `what's blocking arrivals`, `push rates for next week`, `run night audit reconciliation`, `occupancy and ADR for the month`, `which restriction is closing this date`."
author: "DigiGrowthAgency"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - stayntouch-pp-cli
---

# Stayntouch — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `stayntouch-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer:
   ```bash
   npx -y @mvanhorn/printing-press install stayntouch --cli-only
   ```
2. Verify: `stayntouch-pp-cli --version`
3. Ensure `$GOPATH/bin` (or `$HOME/go/bin`) is on `$PATH`.

If the `npx` install fails before this CLI has a public-library category, install Node or use the category-specific Go fallback after publish.

If `--version` reports "command not found" after install, the install step did not put the binary on `$PATH`. Do not proceed with skill commands until verification succeeds.

Stayntouch ships a 152-endpoint Connect API but no CLI, no SDK, and onboarding is gated by NDA. This CLI generates typed agent-native commands for every endpoint, caches OAuth2 tokens with auto-refresh, mirrors reservations/rates/restrictions into local SQLite with FTS5, and adds compound commands like `desk blocked-arrivals`, `rates push --dry-run`, `audit reconcile`, and `analytics kpi` that no API call can answer alone.

## When to Use This CLI

Use this CLI any time an agent needs Stayntouch data shaped for shell pipelines or downstream reasoning. Front-desk shift work (`desk blocked-arrivals`, `reservations due-in`, `rooms set-hk`), revenue management (`rates push --dry-run`, `rates calendar`, `restrictions effective`), night audit (`audit reconcile`, `bills stale`), and integration plumbing (`reservations changed --cursor`). Pick this CLI over raw curl when the question requires cross-table joins, dated snapshots, or OAuth2 token management.

## Unique Capabilities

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

## Command Reference

**accounts** — Manage accounts

- `stayntouch-pp-cli accounts get` — Returns a paginated list of accounts filtered by the input parameters. Accounts for requested hotel is returned.
- `stayntouch-pp-cli accounts get-by-id` — Show Account by its identifier.
- `stayntouch-pp-cli accounts post` — Create a new Company/Travel Agent Account for the provided Hotel
- `stayntouch-pp-cli accounts put-by-id` — Update the Account by its identifier

**addons** — Manage addons

- `stayntouch-pp-cli addons get` — Returns a paginated list of addons filtered by the input parameters. Addons for requested hotel is returned.
- `stayntouch-pp-cli addons get-by-id` — Show the details of a addon by its identifier.
- `stayntouch-pp-cli addons get-translations` — Returns a paginated list of addon translations in selected guest languages filtered by the input parameter(s).
- `stayntouch-pp-cli addons post` — Create Addon for the provided hotel
- `stayntouch-pp-cli addons put-by-id` — Update addon by its identifier.

**bills** — Manage bills

- `stayntouch-pp-cli bills get-direct` — Returns a paginated list of direct bills filtered by the input parameters.
- `stayntouch-pp-cli bills get-invoices-per-day` — Returns a list of summarized direct debit invoices per past date
- `stayntouch-pp-cli bills get-revenue` — Returns a list of revenue posted for a given date, grouped by charge code.

**cancellation-policies** — Manage cancellation policies

- `stayntouch-pp-cli cancellation-policies` — Returns a paginated list of cancellation policy translations in selected guest languages filtered by the input...

**charge-codes** — Manage charge codes

- `stayntouch-pp-cli charge-codes` — Returns a paginated list of charge code translations in selected guest languages filtered by the input parameter(s).

**deposit-policies** — Manage deposit policies

- `stayntouch-pp-cli deposit-policies` — Returns a paginated list of deposit policy translations in selected guest languages filtered by the input parameter(s).

**groups** — Manage groups

- `stayntouch-pp-cli groups get` — Returns a paginated list of groups filtered by the input parameters. Groups for requested hotel is returned.
- `stayntouch-pp-cli groups get-by-id` — Show Group by its identifier.
- `stayntouch-pp-cli groups post` — Create a new Group for the provided Hotel
- `stayntouch-pp-cli groups put-by-id` — Update the Group by its identifier

**guests** — Manage guests

- `stayntouch-pp-cli guests get` — Returns a paginated list of guest details filtered by the input parameters.
- `stayntouch-pp-cli guests get-by-id` — Show the details of a guest by its identifier.
- `stayntouch-pp-cli guests post` — Create guest details for the hotel chain.
- `stayntouch-pp-cli guests put-by-id` — Update the details of a guest by its identifier.

**hotels** — Manage hotels

- `stayntouch-pp-cli hotels get` — Returns a paginated list of hotels filtered by the input parameters.
- `stayntouch-pp-cli hotels get-by-id` — Show the details of a hotel by its identifier.

**hourly-reservations** — Manage hourly reservations

- `stayntouch-pp-cli hourly-reservations` — Create hourly reservation for the provided hotel

**inventories** — Manage inventories

- `stayntouch-pp-cli inventories get` — Returns a list of inventories filtered by the input parameters. Inventories for requested hotel and room type is...
- `stayntouch-pp-cli inventories post-sell-limits` — Create sell limits for the hotel.

**memberships** — Manage memberships


**oauth** — Manage oauth

- `stayntouch-pp-cli oauth get-authorize` — Link used to authenticate and authorize the application. The authorization code and state will be sent to the...
- `stayntouch-pp-cli oauth post-revoke` — Revoke an access token.
- `stayntouch-pp-cli oauth post-token` — Retreive an access token using the authorization code or client credentials flow. Also supports getting a new access...

**posting-accounts** — Manage posting accounts

- `stayntouch-pp-cli posting-accounts get` — Returns a paginated list of posting accounts filtered by the input parameters. Posting Accounts for requested hotel...
- `stayntouch-pp-cli posting-accounts get-by-id` — Show the details of a posting account by its identifier.
- `stayntouch-pp-cli posting-accounts post` — Create Posting Account for the provided hotel

**rates** — Manage rates

- `stayntouch-pp-cli rates get-by-id` — Show the details of a rate by its identifier.
- `stayntouch-pp-cli rates get-translations` — Returns a paginated list of rate translations in selected guest languages filtered by the input parameter(s).
- `stayntouch-pp-cli rates post` — Create a new Rate for the provided Hotel
- `stayntouch-pp-cli rates put-by-id` — Update a Rate for the provided Hotel

**reservations** — Manage reservations

- `stayntouch-pp-cli reservations get` — Returns a paginated list of reservations filtered by the input parameters. Reservations for all hotels in the...
- `stayntouch-pp-cli reservations get-by-id` — Show the details of a reservation by its identifier.
- `stayntouch-pp-cli reservations get-checked-in` — Returns a paginated list of checked-in reservations filtered by the input parameters. Reservations for all hotels in...
- `stayntouch-pp-cli reservations get-due-in` — Returns a paginated list of due-in reservations filtered by the input parameters. Reservations for all hotels in the...
- `stayntouch-pp-cli reservations get-summary` — Returns a paginated list of reservation summary filtered by the input parameters. This will the smaller version of...
- `stayntouch-pp-cli reservations post` — Create reservation for the provided hotel
- `stayntouch-pp-cli reservations put-by-id` — Update reservation by its identifier

**restrictions** — Manage restrictions

- `stayntouch-pp-cli restrictions delete-house` — Delete restrictions for the hotel on the House level
- `stayntouch-pp-cli restrictions delete-rate` — Delete restrictions for the hotel on the Rate level
- `stayntouch-pp-cli restrictions delete-rate-type` — Delete restrictions for the hotel on the Rate type level
- `stayntouch-pp-cli restrictions delete-room-rate` — Delete restrictions for the hotel on the Room Rate level
- `stayntouch-pp-cli restrictions delete-room-type` — Delete restrictions for the hotel on the Room type level
- `stayntouch-pp-cli restrictions get-house` — Returns a list of house restrictions filtered by the input parameters.
- `stayntouch-pp-cli restrictions get-rate` — Returns a list of rate level restrictions filtered by the input parameters.
- `stayntouch-pp-cli restrictions get-rate-type` — Returns a list of rate type restrictions filtered by the input parameters.
- `stayntouch-pp-cli restrictions get-room-rate` — Returns a list of room rate restrictions filtered by the input parameters.
- `stayntouch-pp-cli restrictions get-room-type` — Returns a list of room type restrictions filtered by the input parameters.
- `stayntouch-pp-cli restrictions post-house` — Create restrictions for the hotel on the House level
- `stayntouch-pp-cli restrictions post-rate` — Create restrictions for the hotel on the Rate level
- `stayntouch-pp-cli restrictions post-rate-type` — Create restrictions for the hotel on the Rate type level
- `stayntouch-pp-cli restrictions post-room-rate` — Update restrictions for the hotel on the Room Rate level
- `stayntouch-pp-cli restrictions post-room-type` — Create restrictions for the hotel on the Room type level

**room-types** — Manage room types

- `stayntouch-pp-cli room-types get-by-id` — Show the details of a room type by its identifier.
- `stayntouch-pp-cli room-types get-translations` — Returns a paginated list of room type translations in selected guest languages filtered by the input parameter(s).

**rooms** — Manage rooms

- `stayntouch-pp-cli rooms get` — Returns a paginated list of rooms filtered by the input parameters. Rooms of requested hotel is returned.
- `stayntouch-pp-cli rooms get-by-id` — Show the details of a room by its identifier.


### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
stayntouch-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching command from this CLI's curated feature index. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query.

## Recipes


### 6am pre-shift report

```bash
stayntouch-pp-cli desk blocked-arrivals --json --select reservation_id,guest_first_name,guest_last_name,assigned_room_id
```

Pipe to Slack or email; non-zero exit triggers an alert if any room is blocking an arrival.

### Rate push diff (dry-run)

```bash
stayntouch-pp-cli rates push --dry-run --json
```

Always dry-run first. Pass `--from-csv rates.csv` to include real rows; without it the diff is empty. Output groups rows into changed / no-op / new before you flip `--dry-run` off.

### Webhook self-heal cron

```bash
stayntouch-pp-cli reservations changed --since 5m --cursor webhook-backfill --json
```

Run every minute; replays any reservation modified in the last 5 minutes that your webhook receiver missed.

### Monthly KPI export

```bash
stayntouch-pp-cli analytics kpi --from 2026-04-01 --to 2026-04-30 --json --select date,occupancy,adr,revpar
```

Pull the standard PMS metrics for one property. Wrap in a shell loop with `--profile` to fan out across multiple properties.

### Night audit gate

```bash
stayntouch-pp-cli audit reconcile --date 2026-05-11 --json
```

Exit code is the gate: 0 = clean, non-zero = exceptions present. Wire the exit code into your monitoring pipeline.

## Auth Setup

OAuth2 with two flows: `auth login --client-id --client-secret` for client-credentials (server-to-server), or `auth login --interactive` for authorization-code (opens a browser, runs a local callback). Tokens are cached at `~/.config/stayntouch-pp-cli/token.json` with auto-refresh on 401. Run `auth logout` to revoke. Multi-property setups can use `--profile <name>` to switch credential sets.

Run `stayntouch-pp-cli doctor` to verify setup.

## Agent Mode

Add `--agent` to any command. Expands to: `--json --compact --no-input --no-color --yes`.

- **Pipeable** — JSON on stdout, errors on stderr
- **Filterable** — `--select` keeps a subset of fields. Dotted paths descend into nested structures; arrays traverse element-wise. Critical for keeping context small on verbose APIs:

  ```bash
  stayntouch-pp-cli accounts get --hotel-id 550e8400-e29b-41d4-a716-446655440000 --agent --select id,name,status
  ```
- **Previewable** — `--dry-run` shows the request without sending
- **Offline-friendly** — sync/search commands can use the local SQLite store when available
- **Non-interactive** — never prompts, every input is a flag
- **Explicit retries** — use `--idempotent` only when an already-existing create should count as success, and `--ignore-missing` only when a missing delete target should count as success

### Response envelope

Commands that read from the local store or the API wrap output in a provenance envelope:

```json
{
  "meta": {"source": "live" | "local", "synced_at": "...", "reason": "..."},
  "results": <data>
}
```

Parse `.results` for data and `.meta.source` to know whether it's live or local. A human-readable `N results (live)` summary is printed to stderr only when stdout is a terminal — piped/agent consumers get pure JSON on stdout.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
stayntouch-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
stayntouch-pp-cli feedback --stdin < notes.txt
stayntouch-pp-cli feedback list --json --limit 10
```

Entries are stored locally at `~/.stayntouch-pp-cli/feedback.jsonl`. They are never POSTed unless `STAYNTOUCH_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `STAYNTOUCH_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. Three sinks are supported:

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` (tmp + rename) |
| `webhook:<url>` | POST the output body to the URL (`application/json` or `application/x-ndjson` when `--compact`) |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures return non-zero and log the URL + HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled agent calls the same command every run with the same configuration - HeyGen's "Beacon" pattern.

```
stayntouch-pp-cli profile save briefing --json
stayntouch-pp-cli --profile briefing accounts get --hotel-id 550e8400-e29b-41d4-a716-446655440000
stayntouch-pp-cli profile list --json
stayntouch-pp-cli profile show briefing
stayntouch-pp-cli profile delete briefing --yes
```

Explicit flags always win over profile values; profile values win over defaults. `agent-context` lists all available profiles under `available_profiles` so introspecting agents discover them at runtime.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 2 | Usage error (wrong arguments) |
| 3 | Resource not found |
| 4 | Authentication required |
| 5 | API error (upstream issue) |
| 7 | Rate limited (wait and retry) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `stayntouch-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

Install the MCP binary from this CLI's published public-library entry or pre-built release, then register it:

```bash
claude mcp add stayntouch-pp-mcp -- stayntouch-pp-mcp
```

Verify: `claude mcp list`

## Direct Use

1. Check if installed: `which stayntouch-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   stayntouch-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `stayntouch-pp-cli <command> --help`.
