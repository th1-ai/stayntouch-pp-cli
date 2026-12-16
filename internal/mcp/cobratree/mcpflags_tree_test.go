// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cobratree

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/spf13/cobra"
	"stayntouch-pp-cli/internal/cli"
)

// pathLikeDescription is an independent check of the schema text: a flag
// whose help text says it takes a local path, a URL or a destination must
// not be offered to a tool call.
var pathLikeDescription = regexp.MustCompile(`(?i)\bpath to\b|\bfile path\b|\bdatabase path\b|\bfile\b|\bdirectory\b|\bfolder\b|\burl\b|\bwebhook\b|\bsink\b`)

var controlPlaneSchemaNames = []string{"base-url", "client", "config", "db", "deliver", "input", "out", "output", "profile", "token"}

// TestRealTreeSchemaHasNoControlPlaneFlags walks this CLI's real command tree
// and checks every registered tool schema.
func TestRealTreeSchemaHasNoControlPlaneFlags(t *testing.T) {
	s := server.NewMCPServer("test", "0.0.0")
	RegisterAll(s, cli.RootCmd(), func() (string, error) { return "/nonexistent", nil })
	tools := s.ListTools()
	want, mirrored := 0, 0
	walk(cli.RootCmd(), nil, func(cmd *cobra.Command, path []string) {
		switch classify(cmd) {
		case commandHidden, commandEndpoint, commandFramework:
			return
		}
		if !cmd.Runnable() || toolNameForPath(path) == "" {
			return
		}
		mirrored++
		if !mcpToolParamsFor(cmd).unusable {
			want++
		}
	})
	if mirrored == 0 || len(tools) != want {
		t.Fatalf("%d tools registered, want %d of %d mirrored commands", len(tools), want, mirrored)
	}
	for name, st := range tools {
		for prop, def := range st.Tool.InputSchema.Properties {
			for _, blocked := range controlPlaneSchemaNames {
				if prop == blocked {
					t.Errorf("tool %s offers control-plane flag %q", name, prop)
				}
			}
			m, _ := def.(map[string]any)
			desc, _ := m["description"].(string)
			if prop != "args" && pathLikeDescription.MatchString(desc) && !strings.Contains(desc, "@file") {
				t.Errorf("tool %s offers %q, whose help text names a path or destination: %q", name, prop, desc)
			}
		}
	}
}
