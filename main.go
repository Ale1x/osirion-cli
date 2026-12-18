package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// Release builds set this with -ldflags "-X main.version=...".
var version = "dev"

type object = map[string]any

type failure struct {
	Code       int    `json:"code"`
	Message    string `json:"message"`
	Expected   any    `json:"expected,omitempty"`
	Status     int    `json:"status,omitempty"`
	APICode    string `json:"apiCode,omitempty"`
	RetryAfter any    `json:"retryAfter,omitempty"`
}

func (f *failure) Error() string { return f.Message }

func invalid(message string) *failure {
	return &failure{Code: 2, Message: message}
}

const helpTemplate = `{{.Short}}

Usage
  {{if .HasAvailableSubCommands}}osirion COMMAND [options]{{else}}osirion {{.Use}} [options]{{end}}{{if .HasAvailableSubCommands}}

Commands{{range .Commands}}{{if .IsAvailableCommand}}
  {{rpad .Name 10}} {{.Short}}{{end}}{{end}}{{end}}{{if .HasExample}}

Examples
{{.Example}}{{end}}{{if .HasAvailableFlags}}

Options
{{.Flags.FlagUsagesWrapped 84}}{{end}}`

func command(client *http.Client, mode *display) *cobra.Command {
	root := &cobra.Command{
		Version: version,
		Use: "osirion", Short: "Osirion  ·  Fortnite API", Args: cobra.NoArgs,
		SilenceUsage: true, SilenceErrors: true,
		Example: `  osirion list
  osirion schema news
  osirion get news -p lang=en
  osirion list --json
  osirion get --help`,
		RunE: func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetHelpTemplate(helpTemplate)
	root.PersistentFlags().BoolVar(&mode.json, "json", false, "Write JSON for agents and scripts")
	root.PersistentFlags().BoolVar(&mode.text, "human", false, "Show text and tables even when piped")
	root.MarkFlagsMutuallyExclusive("human", "json")
	defaultHelp := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		if !mode.json {
			defaultHelp(cmd, args)
			return
		}
		usage := []string{cmd.UseLine()}
		if cmd == root {
			usage = []string{"osirion list", "osirion schema NAME", "osirion get NAME [--params JSON|-] [--dry-run] [--select PATH] [--limit N] [--fields KEY,...]"}
		}
		json.NewEncoder(cmd.OutOrStdout()).Encode(object{"usage": usage})
	})
	list := &cobra.Command{Use: "list", Short: "List available operations", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if mode.human() {
				return mode.list(cmd.OutOrStdout())
			}
			operations := []object{}
			for _, name := range sortedKeys(catalog) {
				operations = append(operations, object{"name": name, "description": catalog[name].Description})
			}
			return output(cmd, object{"operations": operations})
		}}
	operationArg := func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && mode.human() {
			return nil
		}
		if len(args) != 1 {
			return invalid("Expected an operation from osirion list")
		}
		if _, ok := catalog[args[0]]; !ok {
			return invalid("Unknown operation " + args[0] + ". Run osirion list")
		}
		return nil
	}
	schema := &cobra.Command{Use: "schema NAME", Short: "Show parameters and response fields", Args: operationArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			op := catalog[args[0]]
			op.Name = args[0]
			if mode.human() {
				return mode.schema(cmd.OutOrStdout(), op)
			}
			return output(cmd, op)
		}}
	schema.Example = "  osirion schema news"
	get := newGet(client, operationArg, mode)
	root.AddCommand(list, schema, get)
	for _, cmd := range []*cobra.Command{root, list, schema, get} {
		cmd.Flags().BoolP("help", "h", false, "Show help")
	}
	root.InitDefaultHelpCmd()
	for _, sub := range root.Commands() {
		if sub.Name() == "help" {
			sub.Hidden = true
		}
	}
	return root
}

func newGet(client *http.Client, operationArg cobra.PositionalArgs, mode *display) *cobra.Command {
	var params, path, fields, limit string
	var dryRun bool
	var pairs []string
	get := &cobra.Command{Use: "get NAME", Short: "Query the Fortnite API", Args: operationArg, Example: `  osirion get news -p lang=en
  osirion get cosmetics/search -p name=Peely
  osirion get ranked/modes --select modes --limit 3 --fields modeName`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			flags := cmd.Flags()
			if flags.Changed("select") && slices.Contains(strings.Split(path, "."), "") || flags.Changed("fields") && slices.Contains(strings.Split(fields, ","), "") {
				return invalid("Empty field")
			}
			count := -1
			if flags.Changed("limit") {
				n, err := strconv.ParseUint(limit, 10, 53)
				if err != nil {
					return invalid("Expected a non-negative integer for --limit")
				}
				count = int(n)
			}
			name := args[0]
			endpoint, err := prepare(name, catalog[name], params, pairs, cmd.InOrStdin())
			if err != nil {
				return err
			}
			if dryRun {
				if mode.human() {
					_, err := fmt.Fprintln(cmd.OutOrStdout(), "GET", endpoint)
					return err
				}
				return output(cmd, object{"method": "GET", "url": endpoint})
			}
			data, err := request(client, endpoint)
			if err != nil {
				return err
			}
			result, err := project(data, path, fields, count)
			if err != nil {
				return err
			}
			if mode.human() {
				return mode.result(cmd.OutOrStdout(), name, result, path, fields, count)
			}
			return output(cmd, result)
		}}
	flags := get.Flags()
	flags.StringArrayVarP(&pairs, "param", "p", nil, "Set a `key=value` pair (repeatable)")
	flags.StringVar(&params, "params", "{}", "Pass a `JSON` object or - for stdin")
	flags.BoolVar(&dryRun, "dry-run", false, "Preview the request without sending it")
	flags.StringVar(&path, "select", "", "Select a `path`, e.g. modes.0.seasons")
	flags.StringVar(&fields, "fields", "", "Keep comma-separated `fields`")
	flags.StringVar(&limit, "limit", "", "Return up to `N` items")
	get.MarkFlagsMutuallyExclusive("params", "param")
	return get
}

func output(cmd *cobra.Command, data any) error {
	encoder := json.NewEncoder(cmd.OutOrStdout())
	encoder.SetEscapeHTML(false)
	return encoder.Encode(data)
}

func run(args []string, in io.Reader, out, stderr io.Writer, client *http.Client) int {
	mode := newDisplay(out)
	root := command(client, mode)
	root.SetArgs(append([]string{}, args...))
	root.SetIn(in)
	root.SetOut(out)
	root.SetErr(stderr)
	cmd, err := root.ExecuteC()
	if err != nil {
		var problem *failure
		if !errors.As(err, &problem) {
			problem = invalid(err.Error())
		}
		if mode.human() {
			humanError(stderr, problem, cmd.Flags().Args())
		} else {
			json.NewEncoder(stderr).Encode(object{"error": problem})
		}
		return problem.Code
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, newClient()))
}
