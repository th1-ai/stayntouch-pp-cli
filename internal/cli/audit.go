// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cli

import "github.com/spf13/cobra"

// newAuditCmd is the night-audit parent. It groups exception-list commands
// that join multiple PMS resources (reservations, transactions, bills) into
// the shape a night auditor needs to wrap a business day.
func newAuditCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "audit",
		Short:       "Night-audit exception reports (reconcile, balance checks)",
		Annotations: map[string]string{"mcp:read-only": "true"},
	}
	cmd.AddCommand(newAuditReconcileCmd(flags))
	return cmd
}
