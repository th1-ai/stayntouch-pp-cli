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

// blockedArrival is one row in the blocked-arrivals report — a reservation
// arriving on the target date whose assigned room is not yet inspection-ready.
type blockedArrival struct {
	ReservationID     string `json:"reservation_id"`
	ConfirmationNum   string `json:"confirmation_number,omitempty"`
	GuestName         string `json:"guest_name,omitempty"`
	AssignedRoom      string `json:"assigned_room,omitempty"`
	HKStatus          string `json:"hk_status,omitempty"`
	ServiceStatus     string `json:"service_status,omitempty"`
	ReservationStatus string `json:"reservation_status,omitempty"`
	ArrivalDate       string `json:"arrival_date"`
}

func newDeskBlockedArrivalsCmd(flags *rootFlags) *cobra.Command {
	var date string
	var dbPath string
	var hotelID string

	cmd := &cobra.Command{
		Use:   "blocked-arrivals",
		Short: "List today's arrivals whose assigned room is not yet inspected",
		Long: `Joins reservations arriving on --date with the local rooms table and emits
any whose assigned room is not yet 'inspected'. Exits non-zero on any rows so
the command can drive cron-shaped checks. Pure local read — sync first.`,
		Example: `  stayntouch-pp-cli desk blocked-arrivals --json
  stayntouch-pp-cli desk blocked-arrivals --date 2026-05-11 --hotel-id 42`,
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
				return fmt.Errorf("opening local database: %w\nRun 'stayntouch-pp-cli sync' first.", err)
			}
			defer db.Close()

			// reservations.arrival_date is stored as DATETIME — match by date prefix.
			// rooms.service_status is the closest in-schema proxy for housekeeping
			// readiness; the spec ships 'change_house_keeping_status' as a side
			// table without a status column, so we read room.service_status and
			// also probe the JSON blob for 'house_keeping_status'.
			query := `
				SELECT r.id,
				       COALESCE(r.confirmation_number, ''),
				       COALESCE(json_extract(r.data, '$.guest.first_name'), '') || ' ' ||
				       COALESCE(json_extract(r.data, '$.guest.last_name'), ''),
				       COALESCE(json_extract(ar.data, '$.room_number'),
				                json_extract(ar.data, '$.number'),
				                json_extract(ar.data, '$.room.number'), '') AS assigned_room,
				       COALESCE(json_extract(rm.data, '$.house_keeping_status'),
				                json_extract(rm.data, '$.hk_status'),
				                rm.service_status, ''),
				       COALESCE(rm.service_status, ''),
				       COALESCE(r.status, ''),
				       COALESCE(substr(r.arrival_date, 1, 10), '')
				FROM reservations r
				LEFT JOIN assign_room ar ON ar.reservations_id = r.id
				LEFT JOIN rooms rm ON rm.number = COALESCE(
				    json_extract(ar.data, '$.room_number'),
				    json_extract(ar.data, '$.number'),
				    json_extract(ar.data, '$.room.number'))
				WHERE substr(r.arrival_date, 1, 10) = ?
			`
			argsList := []any{date}
			if hotelID != "" {
				query += ` AND CAST(r.hotel_id AS TEXT) = ?`
				argsList = append(argsList, hotelID)
			}
			query += ` ORDER BY assigned_room, r.id`

			rows, err := db.DB().QueryContext(cmd.Context(), query, argsList...)
			if err != nil {
				return fmt.Errorf("querying arrivals: %w", err)
			}
			defer rows.Close()

			results := []blockedArrival{}
			for rows.Next() {
				var b blockedArrival
				if err := rows.Scan(&b.ReservationID, &b.ConfirmationNum, &b.GuestName,
					&b.AssignedRoom, &b.HKStatus, &b.ServiceStatus,
					&b.ReservationStatus, &b.ArrivalDate); err != nil {
					return err
				}
				b.GuestName = strings.TrimSpace(b.GuestName)
				// Block when room is not 'inspected' (case-insensitive). Empty
				// hk_status is also a block — it means we don't know the room
				// is ready, which is the operationally safe interpretation.
				hk := strings.ToLower(strings.TrimSpace(b.HKStatus))
				if hk == "inspected" {
					continue
				}
				results = append(results, b)
			}
			if err := rows.Err(); err != nil {
				return err
			}

			if err := printJSONFiltered(cmd.OutOrStdout(), results, flags); err != nil {
				return err
			}

			if len(results) > 0 {
				return &cliError{code: 1, err: fmt.Errorf("%d blocked arrival(s) on %s", len(results), date)}
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&date, "date", "", "Arrival date (YYYY-MM-DD); defaults to today")
	cmd.Flags().StringVar(&dbPath, "db", "", "Path to local SQLite store")
	cmd.Flags().StringVar(&hotelID, "hotel-id", "", "Restrict to a single hotel ID")

	// Make --json reachable from this subcommand even when the user runs it
	// without other persistent-flag triggers; rootFlags persistent flags are
	// already inherited so we don't redeclare them.

	// Populate JSON output by default for blocked-arrivals — when stdout is
	// piped, the auto-detect in printOutput already promotes to JSON; for TTY
	// the --json flag is the explicit override.
	_ = json.RawMessage{}
	return cmd
}
