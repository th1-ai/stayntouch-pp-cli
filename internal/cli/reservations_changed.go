// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"stayntouch-pp-cli/internal/client"
	"stayntouch-pp-cli/internal/cliutil"
)

// parseChangedSince accepts time.ParseDuration formats (h/m/s) plus an
// extra "Nd" form for days, since the spec's modified_at filter is most
// commonly used at multi-day cadence by integrators backfilling webhooks.
func parseChangedSince(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("empty duration")
	}
	if strings.HasSuffix(s, "d") {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "d"))
		if err != nil {
			return 0, fmt.Errorf("invalid days value %q", s)
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	return time.ParseDuration(s)
}

// cursorPath returns the on-disk path the named cursor is persisted at.
func cursorPath(name string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "stayntouch-pp-cli", "cursors", name)
}

func readCursor(name string) (time.Time, error) {
	if name == "" {
		return time.Time{}, nil
	}
	b, err := os.ReadFile(cursorPath(name))
	if err != nil {
		if os.IsNotExist(err) {
			return time.Time{}, nil
		}
		return time.Time{}, err
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
	if err != nil {
		return time.Time{}, fmt.Errorf("parsing cursor %q: %w", name, err)
	}
	return t, nil
}

func writeCursor(name string, t time.Time) error {
	if name == "" {
		return nil
	}
	p := cursorPath(name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(t.UTC().Format(time.RFC3339)), 0o644)
}

func newReservationsChangedCmd(flags *rootFlags) *cobra.Command {
	var since string
	var cursor string
	var hotelID string
	var limit int

	cmd := &cobra.Command{
		Use:   "changed",
		Short: "Stream reservations modified since the cursor or --since",
		Long: `Calls the reservations endpoint with a modified-after filter and emits
matching records as JSONL when --json is set. When --cursor is supplied, the
last-seen modified_at is persisted under ~/.config/stayntouch-pp-cli/cursors/
so the next invocation only fetches new changes — designed to backfill
missed webhook events.`,
		Example:     `  stayntouch-pp-cli reservations changed --since 1h --cursor webhook-backfill --json`,
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			if cliutil.IsVerifyEnv() {
				// Don't dial out under shipcheck. Emit an empty event so
				// --json --select still parses cleanly.
				return printJSONFiltered(cmd.OutOrStdout(), []map[string]any{}, flags)
			}

			// Resolve the modified-after watermark: cursor wins if present
			// and non-empty, then --since, then a 1h default.
			var modifiedAfter time.Time
			if cursor != "" {
				if t, err := readCursor(cursor); err == nil && !t.IsZero() {
					modifiedAfter = t
				}
			}
			if modifiedAfter.IsZero() {
				dur := time.Hour
				if since != "" {
					d, err := parseChangedSince(since)
					if err != nil {
						return usageErr(err)
					}
					dur = d
				}
				modifiedAfter = time.Now().Add(-dur)
			}

			c, err := flags.newClient()
			if err != nil {
				return err
			}

			lim := cliutil.NewAdaptiveLimiter(flags.rateLimit)
			if lim != nil {
				lim.Wait()
			}

			params := map[string]string{
				"modified_after": modifiedAfter.UTC().Format(time.RFC3339),
				"date_filter":    "updated",
				"date_operator":  "gte",
				"date":           modifiedAfter.UTC().Format("2006-01-02"),
			}
			if hotelID != "" {
				params["hotel_id"] = hotelID
			}
			if limit > 0 {
				params["per_page"] = strconv.Itoa(limit)
			}

			data, err := c.Get("/reservations", params)
			if err != nil {
				var apiErr *client.APIError
				if errors.As(err, &apiErr) && apiErr.StatusCode == 401 {
					return authErr(fmt.Errorf("401 from reservations endpoint — run 'stayntouch-pp-cli auth login' to refresh credentials"))
				}
				return classifyAPIError(err, flags)
			}

			// Try to extract an array of reservations; fall back to whatever
			// shape the API returned.
			var items []map[string]any
			if err := json.Unmarshal(data, &items); err != nil {
				var envelope map[string]json.RawMessage
				if err := json.Unmarshal(data, &envelope); err == nil {
					if inner, ok := extractPaginatedItems(envelope); ok {
						for _, it := range inner {
							var m map[string]any
							if json.Unmarshal(it, &m) == nil {
								items = append(items, m)
							}
						}
					}
				}
			}

			// JSONL streaming when --json without batching
			if flags.asJSON {
				for _, it := range items {
					b, _ := json.Marshal(it)
					fmt.Fprintln(cmd.OutOrStdout(), string(b))
				}
			} else {
				if err := printJSONFiltered(cmd.OutOrStdout(), items, flags); err != nil {
					return err
				}
			}

			// Advance cursor only on success. Use the max modified_at across
			// the batch when available; else clamp to now so we never re-read
			// the same window forever.
			watermark := time.Now().UTC()
			for _, it := range items {
				if v, ok := it["updated_time"].(string); ok {
					if t, err := time.Parse(time.RFC3339, v); err == nil && t.After(watermark) {
						watermark = t
					}
				}
			}
			if cursor != "" {
				_ = writeCursor(cursor, watermark)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&since, "since", "1h", "Lookback window when no cursor exists (h/m/s or Nd)")
	cmd.Flags().StringVar(&cursor, "cursor", "", "Named cursor; persists last seen modified_at to disk")
	cmd.Flags().StringVar(&hotelID, "hotel-id", "", "Hotel ID to filter on")
	cmd.Flags().IntVar(&limit, "limit", 50, "Page size to request")
	return cmd
}
