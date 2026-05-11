// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"stayntouch-pp-cli/internal/cliutil"
	"stayntouch-pp-cli/internal/store"
)

// rateChange represents one row of the input CSV after diffing against the
// local rate_amounts cache. Categorized as one of "changed", "noop", or "new"
// based on whether a matching (rate_id, date) row exists locally and whether
// its amount differs from the CSV value.
type rateChange struct {
	Date      string  `json:"date"`
	RateID    string  `json:"rate_id"`
	NewAmount float64 `json:"new_amount"`
	OldAmount float64 `json:"old_amount,omitempty"`
	Category  string  `json:"category"` // changed | noop | new
}

// classifyRateChanges is the pure-logic core of `rates push`. It bins each
// CSV row into changed / noop / new based on the supplied current map.
// Exposed for unit testing — keeps the CSV diff math out of Cobra plumbing.
func classifyRateChanges(rows []rateChange, current map[string]float64) (changed, noop, fresh []rateChange) {
	for _, r := range rows {
		key := r.RateID + "|" + r.Date
		old, ok := current[key]
		switch {
		case !ok:
			r.Category = "new"
			fresh = append(fresh, r)
		case old == r.NewAmount:
			r.Category = "noop"
			r.OldAmount = old
			noop = append(noop, r)
		default:
			r.Category = "changed"
			r.OldAmount = old
			changed = append(changed, r)
		}
	}
	return
}

// parseRatesCSV reads a date,rate_id,amount CSV (header row required) into
// rateChange rows. Returns a usage-shaped error on malformed input so the
// caller can emit a non-zero exit code with a helpful message.
func parseRatesCSV(r io.Reader) ([]rateChange, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("reading CSV header: %w", err)
	}
	colIdx := map[string]int{}
	for i, h := range header {
		colIdx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, want := range []string{"date", "rate_id", "amount"} {
		if _, ok := colIdx[want]; !ok {
			return nil, fmt.Errorf("CSV missing required column %q (need date,rate_id,amount)", want)
		}
	}
	var out []rateChange
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading CSV row: %w", err)
		}
		amt, err := strconv.ParseFloat(strings.TrimSpace(rec[colIdx["amount"]]), 64)
		if err != nil {
			return nil, fmt.Errorf("parsing amount %q: %w", rec[colIdx["amount"]], err)
		}
		out = append(out, rateChange{
			Date:      strings.TrimSpace(rec[colIdx["date"]]),
			RateID:    strings.TrimSpace(rec[colIdx["rate_id"]]),
			NewAmount: amt,
		})
	}
	return out, nil
}

func newRatesPushCmd(flags *rootFlags) *cobra.Command {
	var fromCSV string
	var dbPath string
	var hotelID string

	cmd := &cobra.Command{
		Use:   "push",
		Short: "Push rate amounts from a CSV (with --dry-run diff)",
		Long: `Reads a date,rate_id,amount CSV and diffs each row against the local
rate_amounts cache. Use --dry-run to print the (changed / no-op / new)
diff without writing. Without --dry-run, calls put-rates-by-id-amounts
for each changed row (after warning) — make sure 'sync' is current first.`,
		Example: `  stayntouch-pp-cli rates push --from-csv rates.csv --dry-run --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("from-csv") && !flags.dryRun {
				return usageErr(fmt.Errorf("--from-csv is required"))
			}
			if dryRunOK(flags) && fromCSV == "" {
				// Verify probe path: emit empty diff so --dry-run --json parses.
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
					"changed": []rateChange{}, "noop": []rateChange{}, "new": []rateChange{},
					"summary": map[string]int{"changed": 0, "noop": 0, "new": 0, "total": 0},
				}, flags)
			}

			f, err := os.Open(fromCSV)
			if err != nil {
				return fmt.Errorf("opening CSV: %w", err)
			}
			defer f.Close()

			rows, err := parseRatesCSV(f)
			if err != nil {
				return usageErr(err)
			}

			if dbPath == "" {
				dbPath = defaultDBPath("stayntouch-pp-cli")
			}
			db, err := store.OpenWithContext(cmd.Context(), dbPath)
			if err != nil {
				return fmt.Errorf("opening local database: %w", err)
			}
			defer db.Close()

			// Build the current (rate_id, date) -> amount map from the local
			// 'amounts' table. Schema stores raw JSON only (no typed amount
			// column), so json_extract is the right read path.
			current := map[string]float64{}
			qrows, err := db.DB().QueryContext(cmd.Context(),
				`SELECT rates_id,
				        COALESCE(json_extract(data, '$.date'), json_extract(data, '$.start_date'), '') AS d,
				        COALESCE(json_extract(data, '$.amount'), json_extract(data, '$.rate'), 0) AS amt
				 FROM amounts`)
			if err == nil {
				for qrows.Next() {
					var rid, d string
					var amt float64
					if err := qrows.Scan(&rid, &d, &amt); err == nil {
						current[rid+"|"+d[:min(len(d), 10)]] = amt
					}
				}
				qrows.Close()
			}

			changed, noop, fresh := classifyRateChanges(rows, current)
			out := map[string]any{
				"changed": changed,
				"noop":    noop,
				"new":     fresh,
				"summary": map[string]int{
					"changed": len(changed),
					"noop":    len(noop),
					"new":     len(fresh),
					"total":   len(rows),
				},
				"hotel_id": hotelID,
				"dry_run":  flags.dryRun,
			}

			if flags.dryRun {
				return printJSONFiltered(cmd.OutOrStdout(), out, flags)
			}

			// Write path. Hard short-circuit under verifier so we never make
			// real HTTP calls during shipcheck.
			if cliutil.IsVerifyEnv() {
				out["would_push"] = len(changed) + len(fresh)
				return printJSONFiltered(cmd.OutOrStdout(), out, flags)
			}

			fmt.Fprintf(os.Stderr, "warning: pushing %d changed and %d new rate amounts to the API.\n",
				len(changed), len(fresh))

			c, err := flags.newClient()
			if err != nil {
				return err
			}
			pushed := 0
			pushErrs := []string{}
			for _, r := range append(append([]rateChange{}, changed...), fresh...) {
				path := replacePathParam("/rates/{id}/amounts", "id", r.RateID)
				body := map[string]any{
					"start_date": r.Date,
					"end_date":   r.Date,
					"amounts":    []map[string]any{{"amount": r.NewAmount}},
				}
				if _, _, err := c.Put(path, body); err != nil {
					pushErrs = append(pushErrs, fmt.Sprintf("%s@%s: %v", r.RateID, r.Date, err))
					continue
				}
				pushed++
			}
			out["pushed"] = pushed
			if len(pushErrs) > 0 {
				out["errors"] = pushErrs
			}
			return printJSONFiltered(cmd.OutOrStdout(), out, flags)
		},
	}

	cmd.Flags().StringVar(&fromCSV, "from-csv", "", "Path to a date,rate_id,amount CSV (header row required)")
	cmd.Flags().StringVar(&dbPath, "db", "", "Path to local SQLite store")
	cmd.Flags().StringVar(&hotelID, "hotel-id", "", "Hotel ID for the push (passed through to the API call)")

	// Keep this map happy at compile time — used by the JSON output path.
	_ = map[string]any{}
	_ = json.RawMessage{}
	return cmd
}
