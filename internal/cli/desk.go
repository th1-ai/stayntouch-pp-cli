// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"github.com/spf13/cobra"
)

// newDeskCmd is the front-desk parent command. It groups compound commands
// that join multiple PMS resources (arrivals, room status, queues) into the
// shape a front-desk shift actually needs at the start of the day.
func newDeskCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "desk",
		Short:       "Front-desk compound commands (arrivals, room readiness, queues)",
		Annotations: map[string]string{"mcp:read-only": "true"},
	}

	cmd.AddCommand(newDeskBlockedArrivalsCmd(flags))
	return cmd
}
