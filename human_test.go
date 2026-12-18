package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestHumanCommands(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"list"}, "Available operations"},
		{[]string{"get"}, "--params"},
		{[]string{"schema"}, "osirion schema news"},
		{[]string{"schema", "stats/account"}, "required"},
		{[]string{"get", "news", "-p", "lang=it", "--dry-run"}, "GET https://fnapi.osirion.gg/v1/news?lang=it"},
		{[]string{"get", "ranked/modes"}, "Reload"},
		{[]string{"get", "ranked/modes", "--select", "modes.0.modeName"}, "Reload"},
	} {
		out := invoke(t, 0, "", reply(200, `{"success":true,"modes":[{"modeName":"Reload","score":0}]}`), append(tc.args, "--human")...)
		if json.Valid([]byte(out)) || !strings.Contains(out, tc.want) {
			t.Errorf("%v: %s", tc.args, out)
		}
	}
}

func TestHumanErrors(t *testing.T) {
	var out, stderr bytes.Buffer
	status := run([]string{"get", "stats/account", "--human"}, nil, &out, &stderr, newClient())
	if status != 2 || out.Len() != 0 || json.Valid(stderr.Bytes()) || !strings.Contains(stderr.String(), "accountId") {
		t.Fatal(status, out.String(), stderr.String())
	}
}

func TestAgentAndHumanViews(t *testing.T) {
	body := `{"success":true,"items":[1,2,3,4,5,6,7,8,9,10,11]}`
	for _, args := range [][]string{{"get", "news"}, {"get", "news", "--json"}, {"--json", "get", "news"}} {
		out := invoke(t, 0, "", reply(200, body), args...)
		var result struct{ Items []int }
		if json.Unmarshal([]byte(out), &result) != nil || len(result.Items) != 11 {
			t.Fatal(out)
		}
	}
	preview := invoke(t, 0, "", reply(200, body), "get", "news", "--human")
	if !strings.Contains(preview, "Showing 10 of 11") {
		t.Fatal(preview)
	}
	out := invoke(t, 0, "", reply(200, `{"success":true,"news":[{"title":"Title","body":"Text\u001b[31m","id":"hidden-id"}]}`), "get", "news", "--human")
	if !strings.Contains(out, "Title") || strings.Contains(out, "hidden-id") || strings.Contains(out, "\x1b") {
		t.Fatal(out)
	}
	invoke(t, 2, "", nil, "list", "--human", "--json")
}

func TestSimpleParameters(t *testing.T) {
	for _, tc := range []struct {
		name  string
		pairs []string
		want  string
	}{
		{"cosmetics/search", []string{"name=A & B", "name=Peely", "hasVariants=false"}, "hasVariants=false&name=A+%26+B&name=Peely"},
		{"links/lookup-bulk", []string{"linkCodes=solo", "linkCodes=duo"}, "linkCodes=solo%2Cduo"},
		{"discovery/surface-page", []string{"pageToken=a=b"}, "pageToken=a%3Db"},
		{"tournaments/leaderboard", []string{"page=1", "leaderboardEventId=a", "leaderboardEventWindowId=b"}, "page=1"},
	} {
		args := []string{"get", tc.name, "--dry-run"}
		for _, pair := range tc.pairs {
			args = append(args, "-p", pair)
		}
		out := invoke(t, 0, "", nil, args...)
		if !strings.Contains(out, tc.want) {
			t.Fatal(out)
		}
	}
	invoke(t, 2, "", nil, "get", "news", "-p", "lang")
	invoke(t, 2, "", nil, "get", "news", "-p", "lang=it", "--params", "{}")
}
