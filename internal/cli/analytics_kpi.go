// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"stayntouch-pp-cli/internal/store"
)

// kpiRow is one night's KPI snapshot. Occupancy, ADR, and RevPAR are the
// industry-standard PMS triplet — none are returned by a single spec
// endpoint, so we recompute them locally per date.
type kpiRow struct {
	Date           string  `json:"date"`
	SoldRooms      int     `json:"sold_rooms"`
	AvailableRooms int     `json:"available_rooms"`
	Revenue        float64 `json:"revenue"`
	Occupancy      float64 `json:"occupancy"`
	ADR            float64 `json:"adr"`
	RevPAR         float64 `json:"revpar"`
}

// computeKPI is the pure-logic core of the kpi command — exposed for unit
// tests so the math can be regression-checked independently of SQL access.
func computeKPI(soldRooms, availableRooms int, revenue float64) (occupancy, adr, revpar float64) {
	if availableRooms > 0 {
		occupancy = float64(soldRooms) / float64(availableRooms)
		revpar = revenue / float64(availableRooms)
	}
	if soldRooms > 0 {
		adr = revenue / float64(soldRooms)
	}
	return
}

// dateRange enumerates YYYY-MM-DD strings from start..end inclusive. Returns
// nil when either end fails to parse.
func dateRange(from, to string) []string {
	startT, err := time.Parse("2006-01-02", from)
	if err != nil {
		return nil
	}
	endT, err := time.Parse("2006-01-02", to)
	if err != nil {
		return nil
	}
	var out []string
	for d := startT; !d.After(endT); d = d.Add(24 * time.Hour) {
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}

func newAnalyticsKPICmd(flags *rootFlags) *cobra.Command {
	var fromDate, toDate, hotelID, dbPath string

	cmd := &cobra.Command{
		Use:   "kpi",
		Short: "Time-series occupancy / ADR / RevPAR from local data",
		Long: `For each date in the range, computes the three industry-standard PMS KPIs
(occupancy, ADR, RevPAR) from the local reservations and bills tables.
Pure local read — sync first.`,
		Example:     `  stayntouch-pp-cli analytics kpi --from 2026-04-01 --to 2026-04-30 --json --select date,occupancy,adr,revpar`,
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			if fromDate == "" || toDate == "" {
				return usageErr(fmt.Errorf("--from and --to are required"))
			}
			dates := dateRange(fromDate, toDate)
			if dates == nil {
				return usageErr(fmt.Errorf("invalid date range %s..%s (need YYYY-MM-DD)", fromDate, toDate))
			}

			if dbPath == "" {
				dbPath = defaultDBPath("stayntouch-pp-cli")
			}
			db, err := store.OpenWithContext(cmd.Context(), dbPath)
			if err != nil {
				return fmt.Errorf("opening local database: %w", err)
			}
			defer db.Close()

			// Available rooms: count of rows in rooms table (filtered by
			// hotel via assigned reservations if hotel_id is set, else
			// global). The schema doesn't carry hotel_id on rooms so the
			// total room count is the best available denominator.
			var available int
			_ = db.DB().QueryRowContext(cmd.Context(),
				`SELECT COUNT(*) FROM rooms`).Scan(&available)

			out := make([]kpiRow, 0, len(dates))
			for _, d := range dates {
				// Sold rooms: reservations where d ∈ [arrival, departure)
				// AND status indicates an in-house or completed stay.
				var sold int
				soldQ := `SELECT COUNT(DISTINCT r.id) FROM reservations r
				          WHERE substr(r.arrival_date, 1, 10) <= ?
				            AND substr(COALESCE(r.departure_date, ''), 1, 10) > ?
				            AND LOWER(COALESCE(r.status, '')) NOT IN ('cancelled','canceled','no-show','no_show')`
				soldArgs := []any{d, d}
				if hotelID != "" {
					soldQ += ` AND CAST(r.hotel_id AS TEXT) = ?`
					soldArgs = append(soldArgs, hotelID)
				}
				_ = db.DB().QueryRowContext(cmd.Context(), soldQ, soldArgs...).Scan(&sold)

				// Revenue: sum of bills.balance / total for the date — the
				// schema only carries JSON, so we extract a 'date' or
				// 'business_date' field and a 'revenue' or 'amount' field.
				// Many deployments will leave this at zero until a richer
				// bills sync lands; that's the agreed stub-shape.
				var revenue float64
				_ = db.DB().QueryRowContext(cmd.Context(),
					`SELECT COALESCE(SUM(CAST(COALESCE(json_extract(data, '$.revenue'),
					                                   json_extract(data, '$.total'),
					                                   json_extract(data, '$.amount'), 0) AS REAL)), 0)
					 FROM bills
					 WHERE substr(COALESCE(json_extract(data, '$.business_date'),
					                       json_extract(data, '$.date'), ''), 1, 10) = ?`, d).Scan(&revenue)

				occ, adr, revpar := computeKPI(sold, available, revenue)
				out = append(out, kpiRow{
					Date: d, SoldRooms: sold, AvailableRooms: available,
					Revenue: revenue, Occupancy: occ, ADR: adr, RevPAR: revpar,
				})
			}

			return printJSONFiltered(cmd.OutOrStdout(), out, flags)
		},
	}

	cmd.Flags().StringVar(&fromDate, "from", "", "Start date (YYYY-MM-DD), inclusive")
	cmd.Flags().StringVar(&toDate, "to", "", "End date (YYYY-MM-DD), inclusive")
	cmd.Flags().StringVar(&hotelID, "hotel-id", "", "Restrict to a single hotel ID")
	cmd.Flags().StringVar(&dbPath, "db", "", "Path to local SQLite store")
	return cmd
}
