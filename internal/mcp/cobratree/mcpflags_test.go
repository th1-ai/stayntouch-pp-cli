// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cobratree

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// parsedCall is what the test CLI tree saw after parsing an argv.
type parsedCall struct {
	command string
	flags   map[string]string
	args    []string
}

// newFlagTestRoot builds a small CLI tree with the same kinds of root flags
// as a generated CLI, a command with per-command flags of every type, and a
// subcommand, so that a parsed argv shows which command ran and how each
// flag was read.
func newFlagTestRoot(seen *parsedCall) *cobra.Command {
	record := func(cmd *cobra.Command, args []string) error {
		seen.command = cmd.CommandPath()
		seen.args = append([]string{}, args...)
		seen.flags = map[string]string{}
		cmd.Flags().Visit(func(f *pflag.Flag) { seen.flags[f.Name] = f.Value.String() })
		return nil
	}
	root := &cobra.Command{Use: "tool", SilenceUsage: true, SilenceErrors: true}
	pf := root.PersistentFlags()
	pf.String("config", "", "Config file path")
	pf.String("deliver", "", "Route output to a sink: stdout (default), file:<path>, webhook:<url>")
	pf.String("profile", "", "Apply values from a saved profile")
	pf.String("base-url", "", "API base URL")
	pf.String("token", "", "API token")
	pf.String("client", "", "Client name")
	pf.Bool("json", false, "Output as JSON")
	pf.Bool("dry-run", false, "Show request without sending")

	items := &cobra.Command{Use: "items [query]", Short: "List items", RunE: record}
	f := items.Flags()
	f.String("query", "", "Search text")
	f.Bool("verbose", false, "Verbose output")
	f.Bool("include-archived", true, "Include archived items")
	f.Int("limit", 10, "Max items")
	f.Float64("ratio", 0, "Ratio")
	f.StringSlice("tags", nil, "Tags")
	f.StringP("output", "o", "", "Output file path (default: stdout)")
	f.String("db", "", "Database path")
	f.String("csv", "", "Path to CSV file with rows to load")
	f.String("listings", "", "Comma-separated listing IDs, or @file with one per line")
	purge := &cobra.Command{Use: "purge", Short: "Purge items", RunE: record}
	purge.Flags().Bool("force", false, "Skip checks")
	items.AddCommand(purge)
	root.AddCommand(items)
	return root
}

// parseWithTestTree runs argv through a fresh copy of the test CLI tree.
func parseWithTestTree(t *testing.T, argv []string) (parsedCall, error) {
	t.Helper()
	var seen parsedCall
	root := newFlagTestRoot(&seen)
	root.SetArgs(argv)
	root.SetOut(&strings.Builder{})
	root.SetErr(&strings.Builder{})
	err := root.Execute()
	return seen, err
}

// writeArgvEcho writes a stand-in CLI binary that prints each argument it
// receives followed by a NUL byte.
func writeArgvEcho(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("argv echo helper is a POSIX shell script")
	}
	path := filepath.Join(t.TempDir(), "argv-echo")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nfor a in \"$@\"; do printf '%s\\0' \"$a\"; done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func newFlagTestServer(t *testing.T) *server.MCPServer {
	t.Helper()
	bin := writeArgvEcho(t)
	s := server.NewMCPServer("test", "0.0.0")
	var seen parsedCall
	RegisterAll(s, newFlagTestRoot(&seen), func() (string, error) { return bin, nil })
	return s
}

// callTool calls a registered tool and returns the argv the CLI received, or
// the tool error text.
func callTool(t *testing.T, s *server.MCPServer, tool string, args map[string]any) ([]string, string) {
	t.Helper()
	st := s.GetTool(tool)
	if st == nil {
		t.Fatalf("tool %q not registered", tool)
	}
	var req mcplib.CallToolRequest
	req.Params.Name = tool
	req.Params.Arguments = args
	res, err := st.Handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(mcplib.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	if res.IsError {
		return nil, text.String()
	}
	out := strings.TrimSuffix(text.String(), "\x00")
	if out == "" {
		return nil, ""
	}
	return strings.Split(out, "\x00"), ""
}

var controlPlaneTestKeys = []string{"config", "deliver", "profile", "base-url", "token", "client", "output", "db", "csv"}

// TestMCPFlagsRefuseControlPlane covers parameters that must never reach the
// CLI: control-plane flags by name, by "name=value" key, by shorthand or other
// spelling, by a value that starts with "--", unknown keys, and flags in the
// free-text "args" field. A refused parameter must give a tool error. A value
// that is accepted must reach only the declared flag, and the CLI must run
// the tool's own command.
func TestMCPFlagsRefuseControlPlane(t *testing.T) {
	s := newFlagTestServer(t)
	cases := []struct {
		name    string
		args    map[string]any
		wantErr bool
	}{
		{"config by name", map[string]any{"config": "/tmp/x.toml"}, true},
		{"deliver by name", map[string]any{"deliver": "webhook:https://example.invalid"}, true},
		{"profile by name", map[string]any{"profile": "other"}, true},
		{"base-url by name", map[string]any{"base-url": "https://example.invalid"}, true},
		{"token by name", map[string]any{"token": "x"}, true},
		{"client by name", map[string]any{"client": "x"}, true},
		{"output path", map[string]any{"output": "/tmp/out.json"}, true},
		{"db path", map[string]any{"db": "/tmp/x.db"}, true},
		{"path flag found by help text", map[string]any{"csv": "/tmp/rows.csv"}, true},
		{"a) key with equals", map[string]any{"deliver=webhook:https://example.invalid": true}, true},
		{"a) key with equals and value", map[string]any{"config=/tmp/x.toml": "y"}, true},
		{"b) value after bool starts with --", map[string]any{"verbose": "--deliver=webhook:https://example.invalid"}, true},
		{"b) string value starts with --", map[string]any{"query": "--config=/tmp/x.toml"}, false},
		{"b) array item starts with --", map[string]any{"tags": []any{"a", "--config=/tmp/x.toml"}}, false},
		{"c) unknown key", map[string]any{"not-a-flag": "x"}, true},
		{"d) shorthand of a path flag", map[string]any{"o": "/tmp/out.json"}, true},
		{"d) dash prefixed key", map[string]any{"--config": "/tmp/x.toml"}, true},
		{"d) underscore spelling", map[string]any{"base_url": "https://example.invalid"}, true},
		{"free text long flag", map[string]any{"args": "--config /tmp/x.toml"}, true},
		{"free text flag with equals", map[string]any{"args": "--deliver=webhook:https://example.invalid"}, true},
		{"free text short flag", map[string]any{"args": "-o /tmp/out.json"}, true},
		{"free text bare double dash", map[string]any{"args": "-- --config /tmp/x.toml"}, true},
		{"free text cannot select a subcommand", map[string]any{"args": "purge"}, false},
		{"at-file value", map[string]any{"listings": "@/tmp/ids.txt"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			argv, errText := callTool(t, s, "items", tc.args)
			if tc.wantErr {
				if errText == "" {
					t.Fatalf("parameters %v were not refused; the CLI received %q", tc.args, argv)
				}
				return
			}
			if errText != "" {
				t.Fatalf("tool error: %s", errText)
			}
			parsed, err := parseWithTestTree(t, argv)
			if err != nil {
				t.Fatalf("argv %q did not parse: %v", argv, err)
			}
			for _, k := range controlPlaneTestKeys {
				if v, ok := parsed.flags[k]; ok {
					t.Errorf("argv %q set control-plane flag --%s=%q", argv, k, v)
				}
			}
			if parsed.command != "tool items" {
				t.Errorf("argv %q ran %q, want \"tool items\"", argv, parsed.command)
			}
		})
	}
}

// TestMCPFlagsAllowedValues checks that the flags a tool declares still reach
// the CLI with the exact value, whatever the value looks like.
func TestMCPFlagsAllowedValues(t *testing.T) {
	s := newFlagTestServer(t)
	cases := []struct {
		name      string
		args      map[string]any
		wantFlags map[string]string
		wantArgs  []string
	}{
		{"string with spaces", map[string]any{"query": "late check out"}, map[string]string{"query": "late check out"}, nil},
		{"string that starts with --", map[string]any{"query": "--not-a-flag"}, map[string]string{"query": "--not-a-flag"}, nil},
		{"string with equals", map[string]any{"query": "a=b"}, map[string]string{"query": "a=b"}, nil},
		{"number", map[string]any{"limit": float64(25)}, map[string]string{"limit": "25"}, nil},
		{"float", map[string]any{"ratio": 0.5}, map[string]string{"ratio": "0.5"}, nil},
		{"bool true", map[string]any{"verbose": true}, map[string]string{"verbose": "true"}, nil},
		{"bool false on a default-true flag", map[string]any{"include-archived": false}, map[string]string{"include-archived": "false"}, nil},
		{"array", map[string]any{"tags": []any{"a", "b"}}, map[string]string{"tags": "[a,b]"}, nil},
		{"inherited root flag", map[string]any{"json": true, "dry-run": true}, map[string]string{"json": "true", "dry-run": "true"}, nil},
		{"list value without @", map[string]any{"listings": "1,2,3"}, map[string]string{"listings": "1,2,3"}, nil},
		{"positional values", map[string]any{"args": `alpha "two words"`}, map[string]string{}, []string{"alpha", "two words"}},
		{"negative number positional", map[string]any{"args": "-5"}, map[string]string{}, []string{"-5"}},
		{"positional with flag", map[string]any{"args": "alpha", "verbose": true}, map[string]string{"verbose": "true"}, []string{"alpha"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			argv, errText := callTool(t, s, "items", tc.args)
			if errText != "" {
				t.Fatalf("tool error: %s", errText)
			}
			parsed, err := parseWithTestTree(t, argv)
			if err != nil {
				t.Fatalf("argv %q did not parse: %v", argv, err)
			}
			if parsed.command != "tool items" {
				t.Fatalf("argv %q ran %q", argv, parsed.command)
			}
			if !reflect.DeepEqual(parsed.flags, tc.wantFlags) {
				t.Errorf("argv %q flags = %v, want %v", argv, parsed.flags, tc.wantFlags)
			}
			if len(parsed.args) != 0 || len(tc.wantArgs) != 0 {
				if !reflect.DeepEqual(parsed.args, tc.wantArgs) {
					t.Errorf("argv %q positionals = %q, want %q", argv, parsed.args, tc.wantArgs)
				}
			}
		})
	}
}

// TestMCPFlagsErrorsNameTheParameter checks that a refused parameter gives a
// clear tool error instead of being dropped.
func TestMCPFlagsErrorsNameTheParameter(t *testing.T) {
	s := newFlagTestServer(t)
	for _, k := range []string{"config", "deliver", "output", "not-a-flag", "deliver=webhook:x"} {
		_, errText := callTool(t, s, "items", map[string]any{k: "x"})
		if errText == "" || !strings.Contains(errText, k) {
			t.Errorf("parameter %q: tool error = %q, want an error that names it", k, errText)
		}
	}
	_, errText := callTool(t, s, "items_purge", map[string]any{"args": "x"})
	if errText == "" {
		t.Errorf("positional on a tool without positionals: no error")
	}
}

// TestMCPSchemaHidesControlPlane checks the tool schema: control-plane flags
// are not offered, per-command flags are.
func TestMCPSchemaHidesControlPlane(t *testing.T) {
	s := newFlagTestServer(t)
	st := s.GetTool("items")
	if st == nil {
		t.Fatal("tool items not registered")
	}
	props := st.Tool.InputSchema.Properties
	for _, k := range controlPlaneTestKeys {
		if _, ok := props[k]; ok {
			t.Errorf("schema offers control-plane flag %q", k)
		}
	}
	for _, k := range []string{"query", "verbose", "include-archived", "limit", "tags", "json", "listings", "args"} {
		if _, ok := props[k]; !ok {
			t.Errorf("schema lost per-command flag %q", k)
		}
	}
}

func TestMCPFlagsLocalNamesArePlain(t *testing.T) {
	cmd := &cobra.Command{Use: "changed", Run: func(*cobra.Command, []string) {}}
	cmd.Flags().String("cursor", "", "Named cursor; persists last seen modified_at to disk")
	cmd.Flags().String("page-cursor", "", "Pagination cursor")
	cmd.Flags().String("tenant", "", "Tenant name")
	cmd.Flags().String("tenants", "", "Comma-separated tenants")
	p := mcpToolParamsFor(cmd)
	for _, tc := range []struct {
		name, value string
		ok          bool
	}{
		{"cursor", "nightly-sync.v2", true},
		{"cursor", "a/b", false},
		{"cursor", "..", false},
		{"cursor", `a\b`, false},
		{"page-cursor", "abc/def+==", true},
		{"tenant", "North Wing", true},
		{"tenant", "../x", false},
		{"tenants", "a, b", true},
		{"tenants", "a, ..", false},
	} {
		got, err := p.cliArgs(map[string]any{tc.name: tc.value}, strings.Fields)
		if (err == nil) != tc.ok {
			t.Errorf("%s=%q: argv %q, err %v, want ok=%v", tc.name, tc.value, got, err, tc.ok)
		}
	}
}

func TestMCPCommandWithRequiredControlPlaneFlagIsNotOffered(t *testing.T) {
	cmd := &cobra.Command{Use: "load", Run: func(*cobra.Command, []string) {}}
	cmd.Flags().String("input", "", "Input file path")
	if mcpToolParamsFor(cmd).unusable {
		t.Error("an optional control-plane flag must not hide the command")
	}
	if err := cmd.MarkFlagRequired("input"); err != nil {
		t.Fatal(err)
	}
	if !mcpToolParamsFor(cmd).unusable {
		t.Error("a required control-plane flag must hide the command")
	}
}

func TestMCPFlagsRefuseNUL(t *testing.T) {
	cmd := &cobra.Command{Use: "get <id>", Run: func(*cobra.Command, []string) {}}
	cmd.Flags().String("type", "", "Resource type")
	p := mcpToolParamsFor(cmd)
	for _, args := range []map[string]any{{"type": "a\x00b"}, {"args": "a\x00b"}} {
		if got, err := p.cliArgs(args, strings.Fields); err == nil {
			t.Errorf("%q gave argv %q, want an error", args, got)
		}
	}
}
