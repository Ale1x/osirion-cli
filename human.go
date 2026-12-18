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
	"accounts/lookup-by-account-id-bulk": "Cerca più account per ID Epic",
	"accounts/lookup-by-display-name":    "Cerca un giocatore per nome",
	"aes":                                "Chiavi AES correnti",
	"affiliates/by-slug":                 "Cerca un creatore per codice",
	"augments":                           "Potenziamenti",
	"cosmetics":                          "Catalogo dei cosmetici",
	"cosmetics/banners":                  "Stendardi",
	"cosmetics/search":                   "Cerca cosmetici per nome, set o rarità",
	"cosmetics/sets":                     "Set di cosmetici",
	"cosmetics/upcoming":                 "Cosmetici in arrivo",
	"discovery/surface":                  "Pannelli di Scopri",
	"discovery/surface-page":             "Pagina successiva di Scopri",
	"links/lookup":                       "Cerca un’isola per codice",
	"links/lookup-bulk":                  "Cerca più isole per codice",
	"maps":                               "Mappe disponibili",
	"maps/mode":                          "Mappa di una modalità",
	"news":                               "Notizie di Fortnite",
	"playlists":                          "Playlist",
	"quests":                             "Incarichi",
	"ranked/account-ranks":               "Gradi competitivi di un giocatore",
	"ranked/modes":                       "Modalità classificate e stagioni",
	"season-passes":                      "Pass della stagione",
	"season-passes/battle-pass":          "Pass battaglia",
	"season-passes/festival-pass":        "Pass Festival",
	"season-passes/lego-pass":            "Pass LEGO",
	"season-passes/og-pass":              "Pass OG",
	"shop/crew":                          "Fortnite Crew",
	"shop/item-shop":                     "Negozio oggetti",
	"shop/real-money-bundles":            "Pacchetti acquistabili in valuta reale",
	"stats/account":                      "Statistiche di un giocatore",
	"tournaments":                        "Tornei",
	"tournaments/leaderboard":            "Classifica di un torneo",
	"weapons":                            "Armi",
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
	fmt.Fprintf(w, "Operazioni disponibili · %d\n\n", len(catalog))
	var rows []table.Row
	for _, name := range sortedKeys(catalog) {
		rows = append(rows, table.Row{name, label(name)})
	}
	left := min(36, d.width/2)
	if err := grid(w, table.Row{"Operazione", "Descrizione"}, rows, left, d.width-left-4); err != nil {
		return err
	}
	_, err := fmt.Fprintln(w, "\nProva  osirion schema news  oppure  osirion get news -p lang=it")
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
		details = append(details, "testo, ripetibile")
	} else {
		switch schema["type"] {
		case "array":
			details = append(details, fmt.Sprintf("ripetibile, massimo %v", schema["maxItems"]))
		case "boolean":
			details = append(details, "true o false")
		case "number":
			details = append(details, fmt.Sprintf("intero da %v a %v", schema["minimum"], schema["maximum"]))
		default:
			details = append(details, "testo")
		}
	}
	if v, ok := schema["default"]; ok {
		details = append(details, "predefinito "+fmt.Sprint(v))
	}
	return strings.Join(details, " · ")
}

func (d *display) schema(w io.Writer, op operation) error {
	fmt.Fprintf(w, "%s  ·  %s\n\n", op.Name, label(op.Name))
	var rows []table.Row
	example := "osirion get " + op.Name
	for _, key := range sortedKeys(op.Parameters) {
		p := op.Parameters[key]
		required := "facoltativo"
		if p.Required {
			required = "obbligatorio"
			example += " -p " + key + "=VALORE"
		}
		details := describe(p.Schema)
		if key == "playerPageId" {
			details = "richiesto per surfaceType=PLAYER_PAGE"
		}
		if key == "linkCode" && op.Name == "news" {
			details = "solo con mode=creative"
		}
		rows = append(rows, table.Row{key, required, details})
	}
	if len(rows) > 0 {
		if err := grid(w, table.Row{"Parametro", "Uso", "Valori"}, rows, 24, 12, d.width-42); err != nil {
			return err
		}
	} else {
		fmt.Fprintln(w, "Nessun parametro.")
	}
	fmt.Fprintf(w, "\nCampi  %s\n\n%s\n", strings.Join(op.ResponseFields, ", "), example)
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
		return fmt.Sprintf("%d elementi", len(v))
	case object:
		for _, key := range []string{"name", "title", "displayName", "epic", "id"} {
			if title, ok := v[key].(string); ok {
				return clean(title)
			}
		}
		return fmt.Sprintf("%d campi", len(v))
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
			if err := grid(w, table.Row{"Campo", "Valore"}, details, 28, d.width-32); err != nil {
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
		_, err := fmt.Fprintln(w, "Nessun risultato.")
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
				if _, nested := value.(object); nested && strings.HasSuffix(summary(value), " campi") {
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
		_, err := fmt.Fprintf(w, "Mostrati %d di %d. Usa --json per tutti i dati.\n", shown, total)
		return err
	}
	return nil
}

func humanError(w io.Writer, problem *failure, args []string) {
	msg := strings.NewReplacer(
		"Expected key=value after -p", "Dopo -p usa chiave=valore, ad esempio -p lang=it",
		"--limit requires an array", "Per limitare i risultati seleziona una lista, ad esempio --select modes --limit 3",
		"Expected a non-negative integer for --limit", "Usa un numero intero positivo o zero per --limit",
		"Empty field", "Il nome del campo è vuoto",
		"unknown flag: ", "Opzione sconosciuta: ",
		"Missing playerPageId", "Per PLAYER_PAGE specifica -p playerPageId=ID",
		"linkCode requires mode=creative", "Per linkCode aggiungi -p mode=creative",
		"Expected an operation from osirion list", "Scegli un’operazione con osirion list",
		"Unknown operation ", "Operazione sconosciuta ",
		". Run osirion list", ". Prova osirion list",
		"Missing parameter ", "Parametro richiesto: ",
		"Unknown parameter ", "Parametro sconosciuto: ",
		"Invalid parameter ", "Valore non valido per ",
		"Missing field ", "Campo assente: ",
		"Expected JSON object", "Passa un oggetto JSON o usa -p chiave=valore").Replace(problem.Message)
	if strings.HasPrefix(msg, "unknown command ") {
		msg = "Comando sconosciuto. Usa osirion --help per vedere i comandi."
	}
	fmt.Fprintln(w, "Errore · "+clean(msg))
	if schema, ok := problem.Expected.(object); ok {
		fmt.Fprintln(w, "Valori ammessi ·", describe(schema))
	}
	if problem.Code == 2 && len(args) > 0 && catalog[args[0]].Parameters != nil {
		fmt.Fprintln(w, "Consulta i parametri con osirion schema", args[0])
	} else if problem.Code == 2 && !strings.HasPrefix(msg, "Comando sconosciuto") {
		fmt.Fprintln(w, "Usa osirion get --help per gli esempi.")
	}
	if retry, ok := problem.RetryAfter.(string); ok && problem.Code == 4 {
		fmt.Fprintln(w, "Retry-After:", clean(retry))
	}
}
