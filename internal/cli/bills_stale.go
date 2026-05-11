// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"stayntouch-pp-cli/internal/store"
)

// staleBill is one stale-folio exception: a bill belonging to a reservation
// that checked out more than --hours ago but still has a non-zero balance.
type staleBill struct {
	BillID        string  `json:"bill_id"`
	ReservationID string  `json:"reservation_id,omitempty"`
	CheckedOutAt  string  `json:"checked_out_at,omitempty"`
	Balance       float64 `json:"balance"`
}

func newBillsStaleCmd(flags *rootFlags) *cobra.Command {
	var hours int
	var hotelID, dbPath string

	cmd := &cobra.Command{
		Use:   "stale",
		Short: "List folios with non-zero balance for reservations checked out > N hours ago",
		Long: `Joins bills with reservations on the local store and emits any whose
parent reservation checked out more than --hours ago and still carries a
non-zero balance. Exits non-zero on any rows so cron-shaped invocations
can drive an alert.`,
		Example:     `  stayntouch-pp-cli bills stale --hours 24 --json`,
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			if hours <= 0 {
				hours = 24
			}
			if dbPath == "" {
				dbPath = defaultDBPath("stayntouch-pp-cli")
			}
			db, err := store.OpenWithContext(cmd.Context(), dbPath)
			if err != nil {
				return fmt.Errorf("opening local database: %w", err)
			}
			defer db.Close()

			// Use the reservations_bills join table (resv -> bills) when
			// present, falling back to the standalone bills table when the
			// caller has only synced hotel-level bills. checked_out_at lives
			// in the reservation JSON blob — there's no typed column.
			q := `SELECT b.id,
			             COALESCE(rb.reservations_id, ''),
			             COALESCE(json_extract(r.data, '$.checked_out_at'),
			                      json_extract(r.data, '$.checkout_time'),
			                      r.departure_date, '') AS checked_out_at,
			             CAST(COALESCE(json_extract(b.data, '$.balance'),
			                           json_extract(b.data, '$.balance_due'),
			                           json_extract(b.data, '$.amount_due'), 0) AS REAL) AS balance
			      FROM bills b
			      LEFT JOIN reservations_bills rb ON rb.id = b.id
			      LEFT JOIN reservations r ON r.id = rb.reservations_id
			      WHERE checked_out_at != ''
			        AND datetime(checked_out_at) < datetime('now', '-' || ? || ' hours')
			        AND ABS(balance) > 0.005`
			argsList := []any{hours}
			if hotelID != "" {
				q += ` AND CAST(r.hotel_id AS TEXT) = ?`
				argsList = append(argsList, hotelID)
			}

			rows, err := db.DB().QueryContext(cmd.Context(), q, argsList...)
			if err != nil {
				return fmt.Errorf("querying bills: %w", err)
			}
			defer rows.Close()

			results := []staleBill{}
			for rows.Next() {
				var b staleBill
				if err := rows.Scan(&b.BillID, &b.ReservationID, &b.CheckedOutAt, &b.Balance); err != nil {
					continue
				}
				results = append(results, b)
			}

			out := map[string]any{
				"stale":           results,
				"count":           len(results),
				"threshold_hours": hours,
			}
			if err := printJSONFiltered(cmd.OutOrStdout(), out, flags); err != nil {
				return err
			}
			if len(results) > 0 {
				return &cliError{code: 1, err: fmt.Errorf("%d stale folio(s) past %dh threshold", len(results), hours)}
			}
			return nil
		},
	}

	cmd.Flags().IntVar(&hours, "hours", 24, "Stale threshold in hours")
	cmd.Flags().StringVar(&hotelID, "hotel-id", "", "Restrict to a single hotel ID")
	cmd.Flags().StringVar(&dbPath, "db", "", "Path to local SQLite store")
	_ = json.RawMessage{}
	return cmd
}
