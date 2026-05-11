// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"stayntouch-pp-cli/internal/store"
)

// applicableRestriction is a single restriction row that could apply to the
// requested (date, rate, room_type) tuple, tagged with its scope so the
// precedence resolver can pick the winner deterministically.
type applicableRestriction struct {
	Scope           string `json:"scope"`            // house | rate-type | rate | room-type | room-rate
	RestrictionType string `json:"restriction_type"` // e.g. close, min-stay, cta, ctd
	Value           any    `json:"value,omitempty"`
	SourceID        string `json:"source_id,omitempty"`
	FromDate        string `json:"from_date,omitempty"`
	ToDate          string `json:"to_date,omitempty"`
	RateID          string `json:"rate_id,omitempty"`
	RoomTypeID      string `json:"room_type_id,omitempty"`
}

// scopeOrder defines precedence (most specific wins). Stayntouch publishes
// 5 restriction scopes; per the manifest we treat room-rate as the most
// specific, then room-type, rate, rate-type, and house as the catch-all.
var scopeOrder = []string{"room-rate", "room-type", "rate", "rate-type", "house"}

func scopeRank(scope string) int {
	for i, s := range scopeOrder {
		if s == scope {
			return i
		}
	}
	return len(scopeOrder)
}

// resolveEffectiveRestriction returns the winning restriction by walking the
// scope order (most-specific first). Pure-logic helper kept exported-shape
// for unit tests.
func resolveEffectiveRestriction(applicable []applicableRestriction) *applicableRestriction {
	if len(applicable) == 0 {
		return nil
	}
	best := -1
	bestRank := len(scopeOrder) + 1
	for i, a := range applicable {
		r := scopeRank(a.Scope)
		if r < bestRank {
			bestRank = r
			best = i
		}
	}
	if best < 0 {
		return nil
	}
	return &applicable[best]
}

// dateInRange checks whether target (YYYY-MM-DD) is between from and to
// inclusive. Empty bounds are treated as open-ended on that side.
func dateInRange(target, from, to string) bool {
	t := target
	if len(t) > 10 {
		t = t[:10]
	}
	if from != "" && len(from) >= 10 && t < from[:10] {
		return false
	}
	if to != "" && len(to) >= 10 && t > to[:10] {
		return false
	}
	return true
}

// scanRestrictionsByType reads all rows of resource_type from the generic
// resources table and yields any that match the date / rate / room-type
// filter. Stayntouch returns restriction objects with various shapes
// depending on scope; we look at the common keys with json_extract.
func scanRestrictionsByType(db *store.Store, resourceType, scope, date, rateID, roomTypeID string) ([]applicableRestriction, error) {
	rows, err := db.DB().Query(
		`SELECT id, data FROM resources WHERE resource_type = ?`, resourceType)
	if err != nil {
		// Table empty or never populated — treat as no rows, not an error.
		return nil, nil
	}
	defer rows.Close()

	var out []applicableRestriction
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
		fromDate, _ := obj["from_date"].(string)
		toDate, _ := obj["to_date"].(string)
		if !dateInRange(date, fromDate, toDate) {
			continue
		}
		rid := strFromAny(obj["rate_id"])
		if rateID != "" && rid != "" && rid != rateID {
			continue
		}
		rtID := strFromAny(obj["room_type_id"])
		if roomTypeID != "" && rtID != "" && rtID != roomTypeID {
			continue
		}
		// Each restriction object can carry one or more named restriction
		// values. Emit one row per applicable name so the resolver can
		// distinguish min-stay from close-out at the same scope.
		restrictions, _ := obj["restrictions"].([]any)
		if len(restrictions) == 0 {
			out = append(out, applicableRestriction{
				Scope: scope, SourceID: id, FromDate: fromDate, ToDate: toDate,
				RateID: rid, RoomTypeID: rtID,
				RestrictionType: strFromAny(obj["type"]),
				Value:           obj["value"],
			})
			continue
		}
		for _, r := range restrictions {
			rm, ok := r.(map[string]any)
			if !ok {
				continue
			}
			out = append(out, applicableRestriction{
				Scope: scope, SourceID: id, FromDate: fromDate, ToDate: toDate,
				RateID: rid, RoomTypeID: rtID,
				RestrictionType: strFromAny(rm["type"]),
				Value:           rm["value"],
			})
		}
	}
	return out, nil
}

func strFromAny(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return fmt.Sprintf("%v", x)
	default:
		return fmt.Sprintf("%v", x)
	}
}

func newRestrictionsEffectiveCmd(flags *rootFlags) *cobra.Command {
	var date, rateID, roomTypeID, dbPath string

	cmd := &cobra.Command{
		Use:   "effective",
		Short: "Resolve the winning restriction across the 5 scopes for a date+rate",
		Long: `Walks the synced restriction tables in scope precedence order
(room-rate -> room-type -> rate -> rate-type -> house) and returns the first
applicable rule plus all candidates. Reads from the local store only — the
spec exposes per-scope endpoints but no precedence resolver.`,
		Example:     `  stayntouch-pp-cli restrictions effective --date 2026-07-04 --rate-id BAR --json`,
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			if date == "" || rateID == "" {
				return usageErr(fmt.Errorf("--date and --rate-id are required"))
			}
			if dbPath == "" {
				dbPath = defaultDBPath("stayntouch-pp-cli")
			}
			db, err := store.OpenWithContext(cmd.Context(), dbPath)
			if err != nil {
				return fmt.Errorf("opening local database: %w", err)
			}
			defer db.Close()

			scopes := []struct {
				resource, label string
			}{
				{"restrictions_room_rate", "room-rate"},
				{"restrictions_room_type", "room-type"},
				{"restrictions_rate", "rate"},
				{"restrictions_rate_type", "rate-type"},
				{"restrictions_house", "house"},
			}

			var all []applicableRestriction
			for _, s := range scopes {
				rows, err := scanRestrictionsByType(db, s.resource, s.label, date, rateID, roomTypeID)
				if err != nil {
					continue
				}
				all = append(all, rows...)
			}

			winner := resolveEffectiveRestriction(all)
			out := map[string]any{
				"date":           date,
				"rate_id":        rateID,
				"room_type_id":   strings.TrimSpace(roomTypeID),
				"winner":         winner,
				"all_applicable": all,
			}
			return printJSONFiltered(cmd.OutOrStdout(), out, flags)
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "Date (YYYY-MM-DD) to resolve restrictions for")
	cmd.Flags().StringVar(&rateID, "rate-id", "", "Rate plan ID")
	cmd.Flags().StringVar(&roomTypeID, "room-type-id", "", "Optional room-type ID to consider room-rate / room-type scopes")
	cmd.Flags().StringVar(&dbPath, "db", "", "Path to local SQLite store")
	return cmd
}
