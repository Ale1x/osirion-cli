// Command refresh rebuilds the embedded catalog from Osirion's public API.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

type object = map[string]any

func resolve(value gjson.Result, schemas map[string]gjson.Result) any {
	if ref := value.Get("$ref").String(); ref != "" {
		schema, ok := schemas[strings.TrimPrefix(ref, "#/components/schemas/")]
		if !ok {
			panic("Unresolved schema: " + ref)
		}
		return resolve(schema, schemas)
	}
	if value.IsObject() {
		result := object{}
		for key, item := range value.Map() {
			result[key] = resolve(item, schemas)
		}
		return result
	}
	if value.IsArray() {
		result := []any{}
		for _, item := range value.Array() {
			result = append(result, resolve(item, schemas))
		}
		return result
	}
	return value.Value()
}

func main() {
	client := http.Client{Timeout: 30 * time.Second}
	res, err := client.Get("https://fnapi.osirion.gg/openapi.json")
	if err != nil {
		panic(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		panic(res.Status)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		panic(err)
	}
	if !gjson.ValidBytes(body) {
		panic("Invalid OpenAPI document")
	}
	api := gjson.ParseBytes(body)
	schemas := api.Get("components.schemas").Map()
	catalog := object{}
	for path, route := range api.Get("paths").Map() {
		op := route.Get("get")
		if !op.Exists() || !strings.HasPrefix(path, "/v1/") {
			continue
		}
		params := object{}
		for _, p := range op.Get("parameters").Array() {
			if p.Get("in").String() != "query" {
				panic("Unexpected parameter in " + path)
			}
			item := object{"schema": resolve(p.Get("schema"), schemas), "required": p.Get("required").Bool(), "description": p.Get("description").String()}
			if explode := p.Get("explode"); explode.Exists() {
				item["explode"] = explode.Bool()
			}
			params[p.Get("name").String()] = item
		}
		ref := op.Get("responses.200.content.application/json.schema.$ref").String()
		response := schemas[strings.TrimPrefix(ref, "#/components/schemas/")]
		if !response.Get("properties").IsObject() {
			panic("Missing response schema for " + path)
		}
		fields := []string{}
		response.Get("properties").ForEach(func(key, _ gjson.Result) bool { fields = append(fields, key.String()); return true })
		catalog[strings.TrimPrefix(path, "/v1/")] = object{"parameters": params, "description": op.Get("description").String(), "responseFields": fields}
	}
	if len(catalog) == 0 {
		panic("Empty catalog")
	}
	data, err := json.MarshalIndent(catalog, "", "  ")
	if err != nil {
		panic(err)
	}
	old, err := os.ReadFile("catalog.json")
	if err == nil && reflect.DeepEqual(gjson.ParseBytes(old).Value(), gjson.ParseBytes(data).Value()) {
		fmt.Println("Catalog up to date")
		return
	}
	if err := os.WriteFile("catalog.json", append(data, '\n'), 0644); err != nil {
		panic(err)
	}
}
