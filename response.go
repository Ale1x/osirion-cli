package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func newClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func request(client *http.Client, endpoint string) (object, error) {
	res, err := client.Get(endpoint)
	if err != nil {
		return nil, &failure{Code: 5, Message: err.Error()}
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, &failure{Code: 5, Message: err.Error()}
	}
	var data object
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	parseErr := decoder.Decode(&data)
	if parseErr != nil || decoder.Decode(new(any)) != io.EOF {
		data = nil
	}
	status := res.StatusCode
	if status < 200 || status >= 300 || data["success"] == false {
		message, _ := data["errorMessage"].(string)
		if message == "" {
			message = fmt.Sprintf("Osirion HTTP %d", status)
		}
		apiCode, _ := data["errorCode"].(string)
		problem := &failure{Code: 3, Message: message, Status: status, APICode: apiCode, RetryAfter: json.RawMessage("null")}
		if status == 429 {
			problem.Code = 4
		}
		if retry := res.Header.Get("Retry-After"); retry != "" {
			problem.RetryAfter = retry
		}
		return nil, problem
	}
	if data["success"] != true {
		return nil, &failure{Code: 3, Message: "Invalid Osirion response", Status: status}
	}
	return data, nil
}

func field(data any, key string) (any, error) {
	switch row := data.(type) {
	case object:
		if v, ok := row[key]; ok {
			return v, nil
		}
	case []any:
		i, err := strconv.Atoi(key)
		if err == nil && i >= 0 && i < len(row) && strconv.Itoa(i) == key {
			return row[i], nil
		}
	}
	return nil, invalid("Missing field " + key)
}

func project(data any, path, fields string, limit int) (any, error) {
	if path == "" && fields == "" && limit < 0 {
		return data, nil
	}
	var err error
	if path != "" {
		for _, key := range strings.Split(path, ".") {
			data, err = field(data, key)
			if err != nil {
				return nil, err
			}
		}
	}
	if limit >= 0 {
		rows, ok := data.([]any)
		if !ok {
			return nil, invalid("--limit requires an array")
		}
		data = rows[:min(limit, len(rows))]
	}
	if fields != "" {
		keys := strings.Split(fields, ",")
		pick := func(row any) (object, error) {
			result := object{}
			for _, key := range keys {
				v, err := field(row, key)
				if err != nil {
					return nil, err
				}
				result[key] = v
			}
			return result, nil
		}
		if rows, ok := data.([]any); ok {
			for i, row := range rows {
				rows[i], err = pick(row)
				if err != nil {
					return nil, err
				}
			}
		} else {
			data, err = pick(data)
			if err != nil {
				return nil, err
			}
		}
	}
	return object{"data": data}, nil
}
