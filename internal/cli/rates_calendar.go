// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"

	"stayntouch-pp-cli/internal/store"
)

// calendarCell is one date in the rate calendar matrix. Amount is the most
// recent value seen in the local cache for (rate_id, date).
type calendarCell struct {
	Date   string  `json:"date"`
	Amount float64 `json:"amount"`
}

func newRatesCalendarCmd(flags *rootFlags) *cobra.Command {
	var rateID, fromDate, toDate, dbPath string

	cmd := &cobra.Command{
		Use:   "calendar",
		Short: "Pivot rate amounts into a date x rate-plan calendar",
		Long: `Reads the local rate_amounts cache for one rate plan over a date range
and renders a calendar — JSON matrix when --json, ANSI table otherwise.
Spec returns rate amounts one date at a time; this command does the local
pivot the API doesn't expose.`,
		Example:     `  stayntouch-pp-cli rates calendar --rate-id BAR --from 2026-07-01 --to 2026-07-31 --json`,
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			if rateID == "" {
				return usageErr(fmt.Errorf("--rate-id is required"))
			}
			if dbPath == "" {
				dbPath = defaultDBPath("stayntouch-pp-cli")
			}
			db, err := store.OpenWithContext(cmd.Context(), dbPath)
			if err != nil {
				return fmt.Errorf("opening local database: %w", err)
			}
			defer db.Close()

			// json_extract pulls date and amount out of the per-row JSON;
			// the typed table only has rates_id + JSON blob.
			q := `SELECT COALESCE(json_extract(data, '$.date'),
			                     json_extract(data, '$.start_date'), '') AS d,
			             CAST(COALESCE(json_extract(data, '$.amount'),
			                           json_extract(data, '$.rate'), 0) AS REAL) AS amt
			      FROM amounts
			      WHERE rates_id = ?`
			argsList := []any{rateID}
			if fromDate != "" {
				q += ` AND substr(COALESCE(json_extract(data, '$.date'),
				                           json_extract(data, '$.start_date'), ''), 1, 10) >= ?`
				argsList = append(argsList, fromDate)
			}
			if toDate != "" {
				q += ` AND substr(COALESCE(json_extract(data, '$.date'),
				                           json_extract(data, '$.start_date'), ''), 1, 10) <= ?`
				argsList = append(argsList, toDate)
			}
			q += ` ORDER BY d`

			rows, err := db.DB().QueryContext(cmd.Context(), q, argsList...)
			if err != nil {
				return fmt.Errorf("querying amounts: %w", err)
			}
			defer rows.Close()

			cells := []calendarCell{}
			seen := map[string]bool{}
			for rows.Next() {
				var d string
				var amt float64
				if err := rows.Scan(&d, &amt); err != nil {
					continue
				}
				if len(d) > 10 {
					d = d[:10]
				}
				if d == "" || seen[d] {
					continue
				}
				seen[d] = true
				cells = append(cells, calendarCell{Date: d, Amount: amt})
			}

			sort.Slice(cells, func(i, j int) bool { return cells[i].Date < cells[j].Date })

			out := map[string]any{
				"rate_id": rateID,
				"from":    fromDate,
				"to":      toDate,
				"dates":   cells,
			}
			return printJSONFiltered(cmd.OutOrStdout(), out, flags)
		},
	}

	cmd.Flags().StringVar(&rateID, "rate-id", "", "Rate plan ID to pivot")
	cmd.Flags().StringVar(&fromDate, "from", "", "Start date (YYYY-MM-DD), inclusive")
	cmd.Flags().StringVar(&toDate, "to", "", "End date (YYYY-MM-DD), inclusive")
	cmd.Flags().StringVar(&dbPath, "db", "", "Path to local SQLite store")
	return cmd
}
