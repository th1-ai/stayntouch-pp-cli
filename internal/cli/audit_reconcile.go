// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"stayntouch-pp-cli/internal/store"
)

// auditException is one exception row in the reconcile output. Kept loose
// (json.RawMessage for the underlying record) so each check class can carry
// the slice of metadata it needs without forcing a common schema.
type auditException struct {
	ID     string          `json:"id"`
	Reason string          `json:"reason"`
	Data   json.RawMessage `json:"data,omitempty"`
}

func newAuditReconcileCmd(flags *rootFlags) *cobra.Command {
	var date, dbPath, hotelID string

	cmd := &cobra.Command{
		Use:   "reconcile",
		Short: "Cross-table night-audit exception report",
		Long: `Joins reservations, transactions, and bills locally and emits an
exception list for the supplied --date: no-shows, comp-rate stays without a
comment, in-house reservations with no room-charge transaction, and bills
whose balance disagrees with the sum of charges minus payments. Exits
non-zero when any exception is found.`,
		Example:     `  stayntouch-pp-cli audit reconcile --date 2026-05-11 --json`,
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			if date == "" {
				date = time.Now().Format("2006-01-02")
			}
			if dbPath == "" {
				dbPath = defaultDBPath("stayntouch-pp-cli")
			}
			db, err := store.OpenWithContext(cmd.Context(), dbPath)
			if err != nil {
				return fmt.Errorf("opening local database: %w", err)
			}
			defer db.Close()

			noShows := []auditException{}
			compNoComment := []auditException{}
			inHouseNoCharge := []auditException{}
			folioMismatch := []auditException{}

			// 1. no-shows: arrival_date == date AND status not in
			// (checked-in, checked-out, cancelled, canceled, no-show).
			{
				q := `SELECT id, COALESCE(status, ''), data FROM reservations
				      WHERE substr(arrival_date, 1, 10) = ?`
				argsList := []any{date}
				if hotelID != "" {
					q += ` AND CAST(hotel_id AS TEXT) = ?`
					argsList = append(argsList, hotelID)
				}
				rows, err := db.DB().QueryContext(cmd.Context(), q, argsList...)
				if err == nil {
					for rows.Next() {
						var id, status string
						var raw json.RawMessage
						if err := rows.Scan(&id, &status, &raw); err != nil {
							continue
						}
						s := strings.ToLower(strings.TrimSpace(status))
						if s == "checked-in" || s == "checked_in" ||
							s == "checked-out" || s == "checked_out" ||
							s == "cancelled" || s == "canceled" || s == "no-show" || s == "no_show" {
							continue
						}
						// 'reserved' / 'confirmed' on the arrival date with no
						// check-in row is the no-show shape.
						noShows = append(noShows, auditException{ID: id, Reason: "no_show_pending", Data: raw})
					}
					rows.Close()
				}
			}

			// 2. comp-rate (rate amount = 0) reservations with no notes/comment.
			// The reservations table has no 'rate_amount' column; we read it
			// out of the JSON blob. A zero / missing comments field on a
			// zero-rate stay is the exception. If json_extract returns NULL
			// the SQLite COALESCE keeps us safe.
			{
				q := `SELECT r.id, r.data
				      FROM reservations r
				      WHERE substr(r.arrival_date, 1, 10) <= ?
				        AND substr(COALESCE(r.departure_date, ''), 1, 10) >= ?
				        AND CAST(COALESCE(json_extract(r.data, '$.rate_amount'),
				                          json_extract(r.data, '$.amount'),
				                          json_extract(r.data, '$.total_amount'),
				                          0) AS REAL) = 0`
				argsList := []any{date, date}
				if hotelID != "" {
					q += ` AND CAST(r.hotel_id AS TEXT) = ?`
					argsList = append(argsList, hotelID)
				}
				rows, err := db.DB().QueryContext(cmd.Context(), q, argsList...)
				if err == nil {
					for rows.Next() {
						var id string
						var raw json.RawMessage
						if err := rows.Scan(&id, &raw); err != nil {
							continue
						}
						var notesCount int
						_ = db.DB().QueryRowContext(cmd.Context(),
							`SELECT COUNT(*) FROM reservations_notes WHERE reservations_id = ?`, id).Scan(&notesCount)
						if notesCount > 0 {
							continue
						}
						compNoComment = append(compNoComment, auditException{ID: id, Reason: "comp_no_comment", Data: raw})
					}
					rows.Close()
				}
			}

			// 3. in-house reservations with no room-charge transaction posted
			// for `date`. We look at reservations_transactions and consider
			// any row whose JSON contains a 'date' field matching `date` to
			// be a posted charge. Schema doesn't carry a typed amount column
			// on transactions so we just count rows.
			{
				q := `SELECT r.id, r.data FROM reservations r
				      WHERE substr(r.arrival_date, 1, 10) <= ?
				        AND substr(COALESCE(r.departure_date, ''), 1, 10) > ?
				        AND LOWER(COALESCE(r.status,'')) IN ('checked-in','checked_in','in-house','inhouse')`
				argsList := []any{date, date}
				if hotelID != "" {
					q += ` AND CAST(r.hotel_id AS TEXT) = ?`
					argsList = append(argsList, hotelID)
				}
				rows, err := db.DB().QueryContext(cmd.Context(), q, argsList...)
				if err == nil {
					for rows.Next() {
						var id string
						var raw json.RawMessage
						if err := rows.Scan(&id, &raw); err != nil {
							continue
						}
						var n int
						_ = db.DB().QueryRowContext(cmd.Context(),
							`SELECT COUNT(*) FROM reservations_transactions
							 WHERE reservations_id = ?
							   AND substr(COALESCE(json_extract(data, '$.date'),
							                       json_extract(data, '$.posted_date'), ''), 1, 10) = ?`,
							id, date).Scan(&n)
						if n > 0 {
							continue
						}
						inHouseNoCharge = append(inHouseNoCharge, auditException{
							ID: id, Reason: "in_house_no_room_charge", Data: raw,
						})
					}
					rows.Close()
				}
			}

			// 4. payment/folio mismatch: bills.balance != computed.
			// The bills schema only stores raw JSON; reconstruct charges /
			// payments / balance from json_extract. When the schema doesn't
			// carry the fields, this check yields an empty list rather than
			// failing the build.
			{
				rows, err := db.DB().QueryContext(cmd.Context(),
					`SELECT id, data FROM bills`)
				if err == nil {
					for rows.Next() {
						var id string
						var raw json.RawMessage
						if err := rows.Scan(&id, &raw); err != nil {
							continue
						}
						var obj map[string]any
						if err := json.Unmarshal(raw, &obj); err != nil {
							continue
						}
						stated := toFloat(obj["balance"])
						charges := sumLineAmounts(obj["charges"])
						payments := sumLineAmounts(obj["payments"])
						if charges == 0 && payments == 0 && stated == 0 {
							continue
						}
						computed := charges - payments
						// 1-cent tolerance for currency rounding.
						if absDiff(computed, stated) > 0.01 {
							folioMismatch = append(folioMismatch, auditException{
								ID:     id,
								Reason: fmt.Sprintf("balance_mismatch (stated=%.2f computed=%.2f)", stated, computed),
								Data:   raw,
							})
						}
					}
					rows.Close()
				}
			}

			total := len(noShows) + len(compNoComment) + len(inHouseNoCharge) + len(folioMismatch)
			out := map[string]any{
				"date":     date,
				"hotel_id": hotelID,
				"exceptions": map[string][]auditException{
					"no_shows":                noShows,
					"comp_no_comment":         compNoComment,
					"in_house_no_room_charge": inHouseNoCharge,
					"payment_folio_mismatch":  folioMismatch,
				},
				"summary": map[string]int{
					"total_exceptions":        total,
					"no_shows":                len(noShows),
					"comp_no_comment":         len(compNoComment),
					"in_house_no_room_charge": len(inHouseNoCharge),
					"payment_folio_mismatch":  len(folioMismatch),
				},
			}
			if err := printJSONFiltered(cmd.OutOrStdout(), out, flags); err != nil {
				return err
			}
			if total > 0 {
				return &cliError{code: 1, err: fmt.Errorf("%d audit exception(s) on %s", total, date)}
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&date, "date", "", "Business date (YYYY-MM-DD); defaults to today")
	cmd.Flags().StringVar(&dbPath, "db", "", "Path to local SQLite store")
	cmd.Flags().StringVar(&hotelID, "hotel-id", "", "Restrict to a single hotel ID")
	return cmd
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		var f float64
		fmt.Sscanf(x, "%f", &f)
		return f
	default:
		return 0
	}
}

func sumLineAmounts(v any) float64 {
	arr, ok := v.([]any)
	if !ok {
		return 0
	}
	var sum float64
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		amt := m["amount"]
		if amt == nil {
			amt = m["total"]
		}
		sum += toFloat(amt)
	}
	return sum
}

func absDiff(a, b float64) float64 {
	d := a - b
	if d < 0 {
		return -d
	}
	return d
}
