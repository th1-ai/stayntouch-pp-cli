// Copyright 2026 piersthackray. Licensed under Apache-2.0. See LICENSE.

package cobratree

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// controlPlaneFlagNames are flags that choose where the CLI sends output,
// which credentials, config, profile or base URL it uses, or which local file
// or directory it reads or writes. The person who runs the MCP server sets
// these; a tool call cannot. They are left out of every tool schema and a
// tool call that names one gets an error.
var controlPlaneFlagNames = map[string]bool{
	"audit-dir":       true,
	"base-url":        true,
	"ca-cert":         true,
	"client":          true,
	"config":          true,
	"cookies-file":    true,
	"data-dir":        true,
	"db":              true,
	"deliver":         true,
	"dir":             true,
	"home":            true,
	"input":           true,
	"input-file":      true,
	"insecure":        true,
	"out":             true,
	"out-dir":         true,
	"out-file":        true,
	"output":          true,
	"output-dir":      true,
	"output-file":     true,
	"password-file":   true,
	"profile":         true,
	"receipt-file":    true,
	"tls-server-name": true,
	"token":           true,
}

// localPathUsage matches the help text of a flag whose value is a local file
// or directory, a URL or a destination, so that a flag with a generic name
// (for example --csv, --from, --template) is treated the same way as the
// names above when its help text says it takes a path.
var localPathUsage = regexp.MustCompile(`(?i)\bpath to\b|\bfile path\b|\bdatabase path\b|\bfile\b|\bdirectory\b|\bfolder\b|\burl\b|\bwebhook\b|\bsink\b`)

// atFileUsage matches the help text of a flag that reads a file when its
// value starts with "@". Such a flag stays available, but not with "@".
var atFileUsage = regexp.MustCompile(`(?i)@file\b`)

// localNameUsage matches the help text of a flag whose value becomes the name
// of a local file. Such a flag, and --tenant, takes a plain name over MCP.
var localNameUsage = regexp.MustCompile(`(?i)\bpersists\b.*\bto disk\b`)

func isLocalNameFlag(flag *pflag.Flag) bool {
	return flag.Name == "tenant" || flag.Name == "tenants" || localNameUsage.MatchString(flag.Usage)
}

// isPlainName reports whether each comma-separated part of value is a name
// with no path in it.
func isPlainName(value string) bool {
	if strings.ContainsAny(value, "/\\\x00") {
		return false
	}
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part == "." || part == ".." {
			return false
		}
	}
	return true
}

// mcpArgsParam is the tool parameter that carries positional arguments.
const mcpArgsParam = "args"

func isControlPlaneFlag(fs *pflag.FlagSet, flag *pflag.Flag) bool {
	if flag == nil {
		return true
	}
	names := []string{flag.Name}
	if fs != nil {
		if normalize := fs.GetNormalizeFunc(); normalize != nil {
			names = append(names, string(normalize(fs, flag.Name)))
		}
	}
	for _, name := range names {
		if controlPlaneFlagNames[name] || controlPlaneFlagNames[strings.ReplaceAll(name, "_", "-")] {
			return true
		}
	}
	if flag.Value.Type() == "bool" || atFileUsage.MatchString(flag.Usage) {
		return false
	}
	return localPathUsage.MatchString(flag.Usage)
}

// mcpToolParams is the parameter set of one mirrored tool. The tool schema
// and the check of a tool call are both built from it, so a tool call can
// set exactly the flags that the schema shows.
type mcpToolParams struct {
	options   []mcplib.ToolOption
	flags     map[string]*pflag.Flag
	fixed     map[string]bool
	takesArgs bool
	// unusable is true when the command requires a control-plane flag. A tool
	// call cannot set it, so the command is not offered as a tool.
	unusable bool
}

// mcpToolParamsFor returns the tool parameters for cmd: the visible flags of
// cmd except the control-plane flags, plus "args" when cmd takes positional
// arguments.
func mcpToolParamsFor(cmd *cobra.Command) mcpToolParams {
	p := mcpToolParams{flags: map[string]*pflag.Flag{}, fixed: map[string]bool{}}
	fs := cmd.Flags()
	visit := func(flag *pflag.Flag) {
		if flag == nil || flag.Hidden || flag.Deprecated != "" || flag.Name == mcpArgsParam {
			return
		}
		if _, seen := p.flags[flag.Name]; seen || p.fixed[flag.Name] {
			return
		}
		if isControlPlaneFlag(fs, flag) {
			p.fixed[flag.Name] = true
			if isRequired(flag) {
				p.unusable = true
			}
			return
		}
		p.flags[flag.Name] = flag
		p.options = append(p.options, toolOptionForFlag(flag))
	}
	cmd.InheritedFlags().VisitAll(visit)
	cmd.NonInheritedFlags().VisitAll(visit)
	for name := range controlPlaneFlagNames {
		p.fixed[name] = true
	}
	if commandTakesArgs(cmd) {
		p.takesArgs = true
		p.options = append(p.options, mcplib.WithString(mcpArgsParam, mcplib.Description("Positional arguments for the command, separated by spaces. Use the other parameters for options.")))
	}
	return p
}

// cliArgs turns the arguments of a tool call into CLI arguments. Each flag is
// one item, --name=value, so that a value can never be read as another flag.
// Positional arguments come after "--", so that they can never be read as a
// flag or select a subcommand. A parameter that the schema does not show is an
// error.
func (p mcpToolParams) cliArgs(args map[string]any, split func(string) []string) ([]string, error) {
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var out, positionals []string
	for _, k := range keys {
		v := args[k]
		if k == mcpArgsParam {
			raw, ok := v.(string)
			if v != nil && !ok {
				return nil, fmt.Errorf("parameter %q must be a string", k)
			}
			if strings.TrimSpace(raw) == "" {
				continue
			}
			if !p.takesArgs {
				return nil, fmt.Errorf("this tool takes no positional arguments; remove parameter %q", k)
			}
			for _, tok := range split(raw) {
				if err := checkPositional(tok); err != nil {
					return nil, err
				}
				positionals = append(positionals, tok)
			}
			continue
		}
		flag, ok := p.flags[k]
		if !ok {
			if p.fixed[k] {
				return nil, fmt.Errorf("parameter %q is set by the MCP server configuration and cannot be set by a tool call", k)
			}
			return nil, fmt.Errorf("unknown parameter %q; this tool accepts: %s", k, strings.Join(p.names(), ", "))
		}
		item, err := flagArg(flag, v)
		if err != nil {
			return nil, err
		}
		if item != "" {
			out = append(out, item)
		}
	}
	if len(positionals) > 0 {
		out = append(out, "--")
		out = append(out, positionals...)
	}
	return out, nil
}

func (p mcpToolParams) names() []string {
	names := make([]string, 0, len(p.flags)+1)
	for name := range p.flags {
		names = append(names, name)
	}
	if p.takesArgs {
		names = append(names, mcpArgsParam)
	}
	sort.Strings(names)
	return names
}

// flagArg returns the one CLI argument for flag, or "" when the value leaves
// the flag unset.
func flagArg(flag *pflag.Flag, v any) (string, error) {
	if v == nil {
		return "", nil
	}
	if flag.Value.Type() == "bool" {
		b, ok := v.(bool)
		if !ok {
			s, isString := v.(string)
			parsed, err := strconv.ParseBool(strings.TrimSpace(s))
			if !isString || err != nil {
				return "", fmt.Errorf("parameter %q must be true or false", flag.Name)
			}
			b = parsed
		}
		return "--" + flag.Name + "=" + strconv.FormatBool(b), nil
	}
	var value string
	switch tv := v.(type) {
	case []any:
		parts := make([]string, 0, len(tv))
		for _, item := range tv {
			text, err := scalarText(flag.Name, item)
			if err != nil {
				return "", err
			}
			parts = append(parts, text)
		}
		value = strings.Join(parts, ",")
	default:
		text, err := scalarText(flag.Name, v)
		if err != nil {
			return "", err
		}
		value = text
	}
	if value == "" {
		return "", nil
	}
	if atFileUsage.MatchString(flag.Usage) && strings.HasPrefix(strings.TrimSpace(value), "@") {
		return "", fmt.Errorf("parameter %q does not accept a value that starts with \"@\" (a local file) over MCP; give the values directly", flag.Name)
	}
	if strings.ContainsRune(value, 0) {
		return "", fmt.Errorf("parameter %q contains a NUL character", flag.Name)
	}
	if isLocalNameFlag(flag) && !isPlainName(value) {
		return "", fmt.Errorf("parameter %q must be a plain name without a path", flag.Name)
	}
	return "--" + flag.Name + "=" + value, nil
}

func scalarText(name string, v any) (string, error) {
	switch tv := v.(type) {
	case string:
		return tv, nil
	case float64:
		return strconv.FormatFloat(tv, 'f', -1, 64), nil
	case float32:
		return strconv.FormatFloat(float64(tv), 'f', -1, 32), nil
	case int:
		return strconv.Itoa(tv), nil
	case int64:
		return strconv.FormatInt(tv, 10), nil
	case bool:
		return strconv.FormatBool(tv), nil
	case interface{ String() string }:
		return tv.String(), nil
	default:
		return "", fmt.Errorf("parameter %q has an unsupported value type %T", name, v)
	}
}

// checkPositional refuses a positional argument that looks like a flag. A
// negative number is a value, not a flag, so it is accepted.
func checkPositional(tok string) error {
	if strings.ContainsRune(tok, 0) {
		return fmt.Errorf("argument %q contains a NUL character", tok)
	}
	if !strings.HasPrefix(tok, "-") {
		return nil
	}
	if _, err := strconv.ParseFloat(tok, 64); err == nil && tok != "-" {
		return nil
	}
	return fmt.Errorf("argument %q looks like a flag; positional arguments cannot start with \"-\", use the tool parameters for options", tok)
}
