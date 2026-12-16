// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cobratree

import (
	"context"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/spf13/cobra"
	"stayntouch-pp-cli/internal/cli"
)

// TestRealTreeArgvResolvesToSameCommand builds a call for every registered
// tool of the real tree, with every accepted flag at its default value and a
// positional value when the tool takes one, and checks that the CLI tree
// selects the same command and parses the flags without error.
func TestRealTreeArgvResolvesToSameCommand(t *testing.T) {
	type target struct {
		cmd  *cobra.Command
		path []string
	}
	var targets []target
	walk(cli.RootCmd(), nil, func(cmd *cobra.Command, path []string) {
		switch classify(cmd) {
		case commandHidden, commandEndpoint, commandFramework:
			return
		}
		if cmd.Runnable() && toolNameForPath(path) != "" {
			targets = append(targets, target{cmd, path})
		}
	})
	if len(targets) == 0 {
		t.Fatal("no registered commands in the real tree")
	}
	for _, tg := range targets {
		params := mcpToolParamsFor(tg.cmd)
		args := map[string]any{}
		for name, flag := range params.flags {
			def := flag.DefValue
			switch {
			case flag.Value.Type() == "bool":
				b, err := strconv.ParseBool(def)
				if err == nil {
					args[name] = b
				}
			case def == "" || def == "[]":
			default:
				args[name] = def
			}
		}
		if params.takesArgs {
			args["args"] = "sample-value"
		}
		argv, err := params.cliArgs(args, strings.Fields)
		if err != nil {
			t.Errorf("%v: %v", tg.path, err)
			continue
		}
		root := cli.RootCmd()
		found, rest, err := root.Find(append(append([]string{}, tg.path...), argv...))
		if err != nil {
			t.Errorf("%v: Find: %v", tg.path, err)
			continue
		}
		if found.CommandPath() != tg.cmd.CommandPath() {
			t.Errorf("%v: argv %q selects %q", tg.path, argv, found.CommandPath())
			continue
		}
		if err := found.ParseFlags(rest); err != nil {
			t.Errorf("%v: argv %q: %v", tg.path, argv, err)
			continue
		}
		want := []string{}
		if params.takesArgs {
			want = []string{"sample-value"}
		}
		if got := found.Flags().Args(); !reflect.DeepEqual(append([]string{}, got...), want) {
			t.Errorf("%v: positionals = %q, want %q", tg.path, got, want)
		}
	}
}

func callHandler(t *testing.T, h server.ToolHandlerFunc, args map[string]any) (string, bool) {
	t.Helper()
	var req mcplib.CallToolRequest
	req.Params.Arguments = args
	res, err := h(context.Background(), req)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(mcplib.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	return text.String(), res.IsError
}

// TestRealCLIThroughHandler builds the real CLI binary and runs it through
// the MCP handler with commands that need no network.
func TestRealCLIThroughHandler(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the CLI binary")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool not on PATH")
	}
	bin := filepath.Join(t.TempDir(), "stayntouch-pp-cli")
	if out, err := exec.Command(goBin, "build", "-o", bin, "stayntouch-pp-cli/cmd/stayntouch-pp-cli").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	binPath := func() (string, error) { return bin, nil }

	version, _, err := cli.RootCmd().Find([]string{"version"})
	if err != nil || version.Name() != "version" {
		t.Fatalf("version command not found: %v", err)
	}
	h := shellOutToCLI(binPath, []string{"version"}, mcpToolParamsFor(version))
	if text, isErr := callHandler(t, h, map[string]any{}); isErr || strings.TrimSpace(text) == "" {
		t.Fatalf("version: error=%v output=%q", isErr, text)
	}
	if text, isErr := callHandler(t, h, map[string]any{"json": true}); isErr || strings.TrimSpace(text) == "" {
		t.Fatalf("version --json=true: error=%v output=%q", isErr, text)
	}
	if text, isErr := callHandler(t, h, map[string]any{"config": filepath.Join(home, "other.toml")}); !isErr || !strings.Contains(text, "config") {
		t.Fatalf("config parameter: error=%v output=%q, want a refusal", isErr, text)
	}

	// A positional value after "--": the CLI must parse it as the resource
	// argument and stop at its own required-flag check, which runs before any
	// request.
	imp, _, err := cli.RootCmd().Find([]string{"import"})
	if err != nil || imp.Name() != "import" {
		t.Fatalf("import command not found: %v", err)
	}
	h = shellOutToCLI(binPath, []string{"import"}, mcpToolParamsFor(imp))
	text, isErr := callHandler(t, h, map[string]any{"args": "reservations"})
	if !isErr || !strings.Contains(text, `"input"`) || strings.Contains(text, "unknown") {
		t.Fatalf("import: error=%v output=%q, want the CLI's required-flag error", isErr, text)
	}

	// The import command requires --input, which a tool call cannot set, so it
	// is not offered as a tool.
	s := server.NewMCPServer("test", "0.0.0")
	RegisterAll(s, cli.RootCmd(), binPath)
	if s.GetTool("import") != nil {
		t.Fatal("import is offered as a tool, but a tool call cannot set its required flag")
	}
}
