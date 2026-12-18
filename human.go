package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"golang.org/x/term"
)

type display struct {
	terminal, json, text bool
	width                int
}

func newDisplay(out io.Writer) *display {
	d := &display{width: 96}
	if file, ok := out.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		d.terminal = true
		if width, _, err := term.GetSize(int(file.Fd())); err == nil && width > 0 {
			d.width = min(width, 140)
		}
	}
	return d
}

func (d *display) human() bool { return !d.json && (d.text || d.terminal) }

var labels = map[string]string{
	"accounts/lookup-by-account-id-bulk": "Look up accounts by Epic ID",
	"accounts/lookup-by-display-name":    "Find a player by display name",
	"aes":                                "Current AES keys",
	"affiliates/by-slug":                 "Find a creator by code",
	"augments":                           "Augments",
	"cosmetics":                          "Cosmetics catalog",
	"cosmetics/banners":                  "Banners",
	"cosmetics/search":                   "Search cosmetics by name, set or rarity",
	"cosmetics/sets":                     "Cosmetic sets",
	"cosmetics/upcoming":                 "Upcoming cosmetics",
	"discovery/surface":                  "Discover panels",
	"discovery/surface-page":             "Next Discover page",
	"links/lookup":                       "Look up an island by code",
	"links/lookup-bulk":                  "Look up multiple islands",
	"maps":                               "Available maps",
	"maps/mode":                          "Map for a game mode",
	"news":                               "Fortnite news",
	"playlists":                          "Playlists",
	"quests":                             "Quests",
	"ranked/account-ranks":               "Player ranks",
	"ranked/modes":                       "Ranked modes and seasons",
	"season-passes":                      "Season passes",
	"season-passes/battle-pass":          "Battle Pass",
	"season-passes/festival-pass":        "Festival Pass",
	"season-passes/lego-pass":            "LEGO Pass",
	"season-passes/og-pass":              "OG Pass",
	"shop/crew":                          "Fortnite Crew",
	"shop/item-shop":                     "Item Shop",
	"shop/real-money-bundles":            "Real-money bundles",
	"stats/account":                      "Player statistics",
	"tournaments":                        "Tournaments",
	"tournaments/leaderboard":            "Tournament leaderboard",
	"weapons":                            "Weapons",
}

func label(name string) string {
	if title := labels[name]; title != "" {
		return title
	}
	return catalog[name].Description
}

func grid(w io.Writer, header table.Row, rows []table.Row, widths ...int) error {
	t := table.NewWriter()
	t.SetStyle(table.StyleLight)
	t.Style().Options = table.Options{SeparateHeader: true}
	t.Style().Format.Header = text.FormatDefault
	t.AppendHeader(header)
	t.AppendRows(rows)
	var configs []table.ColumnConfig
	for i, width := range widths {
		configs = append(configs, table.ColumnConfig{Number: i + 1, WidthMax: max(6, width), WidthMaxEnforcer: text.WrapSoft})
	}
	t.SetColumnConfigs(configs)
	_, err := fmt.Fprintln(w, t.Render())
	return err
}

func (d *display) list(w io.Writer) error {
	fmt.Fprintf(w, "Available operations · %d\n\n", len(catalog))
	var rows []table.Row
	for _, name := range sortedKeys(catalog) {
		rows = append(rows, table.Row{name, label(name)})
	}
	left := min(36, d.width/2)
	if err := grid(w, table.Row{"Operation", "Description"}, rows, left, d.width-left-4); err != nil {
		return err
	}
	_, err := fmt.Fprintln(w, "\nTry  osirion schema news  or  osirion get news -p lang=en")
	return err
}

func describe(schema object) string {
	var details []string
	if options, ok := schema["enum"].([]any); ok {
		var values []string
		for _, v := range options {
			values = append(values, fmt.Sprint(v))
		}
		details = append(details, strings.Join(values, ", "))
	} else if schema["oneOf"] != nil {
		details = append(details, "text, repeatable")
	} else {
		switch schema["type"] {
		case "array":
			details = append(details, fmt.Sprintf("repeatable, max %v", schema["maxItems"]))
		case "boolean":
			details = append(details, "true or false")
		case "number":
			details = append(details, fmt.Sprintf("integer from %v to %v", schema["minimum"], schema["maximum"]))
		default:
			details = append(details, "text")
		}
	}
	if v, ok := schema["default"]; ok {
		details = append(details, "default "+fmt.Sprint(v))
	}
	return strings.Join(details, " · ")
}

func (d *display) schema(w io.Writer, op operation) error {
	fmt.Fprintf(w, "%s  ·  %s\n\n", op.Name, label(op.Name))
	var rows []table.Row
	example := "osirion get " + op.Name
	for _, key := range sortedKeys(op.Parameters) {
		p := op.Parameters[key]
		required := "optional"
		if p.Required {
			required = "required"
			example += " -p " + key + "=VALUE"
		}
		details := describe(p.Schema)
		if key == "playerPageId" {
			details = "required for surfaceType=PLAYER_PAGE"
		}
		if key == "linkCode" && op.Name == "news" {
			details = "only with mode=creative"
		}
		rows = append(rows, table.Row{key, required, details})
	}
	if len(rows) > 0 {
		if err := grid(w, table.Row{"Parameter", "Usage", "Values"}, rows, 24, 12, d.width-42); err != nil {
			return err
		}
	} else {
		fmt.Fprintln(w, "No parameters.")
	}
	fmt.Fprintf(w, "\nFields  %s\n\n%s\n", strings.Join(op.ResponseFields, ", "), example)
	return nil
}

// Keep control characters from remote text out of the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func summary(value any) string {
	switch v := value.(type) {
	case nil:
		return "—"
	case []any:
		return fmt.Sprintf("%d items", len(v))
	case object:
		for _, key := range []string{"name", "title", "displayName", "epic", "id"} {
			if title, ok := v[key].(string); ok {
				return clean(title)
			}
		}
		return fmt.Sprintf("%d fields", len(v))
	default:
		return clean(fmt.Sprint(value))
	}
}

func (d *display) result(w io.Writer, name string, result any, path, fields string, limit int) error {
	fmt.Fprintf(w, "%s  ·  %s\n", label(name), name)
	if path != "" || fields != "" || limit >= 0 {
		result = result.(object)["data"]
	}
	switch v := result.(type) {
	case object:
		var details []table.Row
		for _, key := range sortedKeys(v) {
			if name == "accounts/lookup-by-display-name" && path == "" && fields == "" && v["accounts"] != nil && (key == "accountDetails" || key == "accountId") {
				continue
			}
			if key == "success" && path == "" && fields == "" {
				continue
			}
			if _, ok := v[key].([]any); ok {
				continue
			}
			if nested, ok := v[key].(object); ok && path == "" && fields == "" {
				for _, field := range sortedKeys(nested) {
					details = append(details, table.Row{clean(key + "." + field), summary(nested[field])})
				}
			} else {
				details = append(details, table.Row{clean(key), summary(v[key])})
			}
		}
		if len(details) > 0 {
			fmt.Fprintln(w)
			if err := grid(w, table.Row{"Field", "Value"}, details, 28, d.width-32); err != nil {
				return err
			}
		}
		for _, key := range sortedKeys(v) {
			if items, ok := v[key].([]any); ok {
				fmt.Fprintf(w, "\n%s · %d\n", clean(key), len(items))
				if err := d.items(w, items, "", false); err != nil {
					return err
				}
			}
		}
	case []any:
		fmt.Fprintln(w)
		return d.items(w, v, fields, limit >= 0)
	default:
		fmt.Fprintln(w, summary(v))
	}
	return nil
}

func (d *display) items(w io.Writer, items []any, fields string, explicitLimit bool) error {
	if len(items) == 0 {
		_, err := fmt.Fprintln(w, "No results.")
		return err
	}
	total := len(items)
	if !explicitLimit && total > 10 {
		items = items[:10]
	}
	if fields == "" && isNews(items[0]) {
		for _, item := range items {
			row, _ := item.(object)
			fmt.Fprintf(w, "\n%s\n%s\n", text.WrapSoft(summary(row["title"]), d.width), text.WrapSoft(summary(row["body"]), d.width))
		}
		return previewHint(w, len(items), total)
	}
	keys := []string{}
	if fields != "" {
		keys = strings.Split(fields, ",")
	} else if first, ok := items[0].(object); ok {
		for _, key := range append([]string{"name", "modeName", "displayName", "title", "body", "mode", "accountDetails", "accountId", "type", "rarity", "rankingType", "linkCode", "id"}, sortedKeys(first)...) {
			if value, exists := first[key]; exists && !slices.Contains(keys, key) {
				if value == nil || strings.HasSuffix(strings.ToLower(key), "url") || strings.HasPrefix(summary(value), "http") {
					continue
				}
				if _, array := value.([]any); array {
					continue
				}
				if _, nested := value.(object); nested && strings.HasSuffix(summary(value), " fields") {
					continue
				}
				keys = append(keys, key)
				if len(keys) >= min(3, max(1, d.width/24)) {
					break
				}
			}
		}
		if len(keys) == 0 {
			keys = sortedKeys(first)[:min(2, len(first))]
		}
	}
	if len(keys) == 0 {
		for _, item := range items {
			fmt.Fprintln(w, "  "+summary(item))
		}
	} else {
		var header table.Row
		var widths []int
		for _, k := range keys {
			header = append(header, clean(k))
			widths = append(widths, d.width/len(keys)-2)
		}
		var rows []table.Row
		for _, item := range items {
			row, _ := item.(object)
			var cells table.Row
			for _, key := range keys {
				cells = append(cells, summary(row[key]))
			}
			rows = append(rows, cells)
		}
		if err := grid(w, header, rows, widths...); err != nil {
			return err
		}
	}
	return previewHint(w, len(items), total)
}

func isNews(item any) bool {
	row, ok := item.(object)
	return ok && row["title"] != nil && row["body"] != nil
}

func previewHint(w io.Writer, shown, total int) error {
	if total > shown {
		_, err := fmt.Fprintf(w, "Showing %d of %d. Use --json for all results.\n", shown, total)
		return err
	}
	return nil
}

func humanError(w io.Writer, problem *failure, args []string) {
	fmt.Fprintln(w, "Error · "+clean(problem.Message))
	if schema, ok := problem.Expected.(object); ok {
		fmt.Fprintln(w, "Allowed values ·", describe(schema))
	}
	if problem.Code == 2 {
		if len(args) > 0 && catalog[args[0]].Parameters != nil {
			fmt.Fprintln(w, "Check parameters with  osirion schema", args[0])
		} else {
			fmt.Fprintln(w, "Run osirion --help for examples.")
		}
	}
	if retry, ok := problem.RetryAfter.(string); ok && problem.Code == 4 {
		fmt.Fprintln(w, "Retry-After:", clean(retry))
	}
}
