package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/xeipuuv/gojsonschema"
)

//go:generate go run ./internal/refresh
//go:embed catalog.json
var snapshot []byte

type operation struct {
	Name           string               `json:"name,omitempty"`
	Description    string               `json:"description"`
	Parameters     map[string]parameter `json:"parameters"`
	ResponseFields []string             `json:"responseFields"`
}

type parameter struct {
	Required    bool   `json:"required"`
	Description string `json:"description"`
	Explode     *bool  `json:"explode,omitempty"`
	Schema      object `json:"schema"`
}

var catalog map[string]operation

func init() {
	if err := json.Unmarshal(snapshot, &catalog); err != nil {
		panic(err)
	}
}

func sortedKeys[T any](m map[string]T) []string { return slices.Sorted(maps.Keys(m)) }

func prepare(name string, op operation, raw string, pairs []string, in io.Reader) (string, error) {
	if raw == "-" {
		b, err := io.ReadAll(in)
		if err != nil {
			return "", invalid(err.Error())
		}
		raw = string(b)
	}
	var params object
	if json.Unmarshal([]byte(raw), &params) != nil || params == nil {
		return "", invalid("Expected JSON object")
	}
	for _, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || key == "" {
			return "", invalid("Expected key=value after -p")
		}
		schema := op.Parameters[key].Schema
		switch schema["type"] {
		case "boolean", "number":
			var scalar any
			if json.Unmarshal([]byte(value), &scalar) != nil {
				return "", invalid("Invalid parameter " + key)
			}
			params[key] = scalar
		case "array":
			items, _ := params[key].([]any)
			params[key] = append(items, value)
		default:
			if schema["oneOf"] != nil {
				items, _ := params[key].([]any)
				params[key] = append(items, value)
			} else {
				params[key] = value
			}
		}
	}
	for _, key := range sortedKeys(params) {
		if _, ok := op.Parameters[key]; !ok {
			return "", invalid("Unknown parameter " + key)
		}
	}
	query := url.Values{}
	for _, key := range sortedKeys(op.Parameters) {
		param := op.Parameters[key]
		value, ok := params[key]
		if !ok {
			if param.Required {
				return "", invalid("Missing parameter " + key)
			}
			continue
		}
		schema := param.Schema
		// OpenAPI's int32 format is only an annotation in JSON Schema.
		if schema["format"] == "int32" {
			schema = maps.Clone(schema)
			schema["type"] = "integer"
		}
		result, err := gojsonschema.Validate(gojsonschema.NewGoLoader(schema), gojsonschema.NewGoLoader(value))
		if err != nil {
			return "", err
		}
		if !result.Valid() {
			return "", &failure{Code: 2, Message: "Invalid parameter " + key, Expected: param.Schema}
		}
		if items, ok := value.([]any); ok {
			var values []string
			for _, item := range items {
				values = append(values, fmt.Sprint(item))
			}
			if param.Explode != nil && *param.Explode {
				query[key] = values
			} else {
				query.Set(key, strings.Join(values, ","))
			}
		} else {
			query.Set(key, fmt.Sprint(value))
		}
	}
	if params["surfaceType"] == "PLAYER_PAGE" && params["playerPageId"] == nil {
		return "", invalid("Missing playerPageId")
	}
	if name == "news" && params["linkCode"] != nil && params["mode"] != "creative" {
		return "", invalid("linkCode requires mode=creative")
	}
	endpoint := url.URL{Scheme: "https", Host: "fnapi.osirion.gg", Path: "/v1/" + name, RawQuery: query.Encode()}
	return endpoint.String(), nil
}
