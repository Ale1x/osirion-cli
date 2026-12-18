package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func invoke(t *testing.T, code int, input string, transport roundTrip, args ...string) string {
	t.Helper()
	client := newClient()
	if transport == nil {
		transport = func(r *http.Request) (*http.Response, error) {
			t.Fatalf("unexpected request %s", r.URL)
			return nil, nil
		}
	}
	client.Transport = transport
	var stdout, stderr bytes.Buffer
	status := run(args, strings.NewReader(input), &stdout, &stderr, client)
	if status != code {
		t.Fatalf("%v: got %d want %d: %s %s", args, status, code, stdout.String(), stderr.String())
	}
	if status != 0 {
		if stdout.Len() != 0 {
			t.Fatal(stdout.String())
		}
		var report struct{ Error failure }
		if json.Unmarshal(stderr.Bytes(), &report) != nil || report.Error.Code != code || report.Error.Message == "" {
			t.Fatal(stderr.String())
		}
		return stderr.String()
	}
	if stderr.Len() != 0 {
		t.Fatal(stderr.String())
	}
	return stdout.String()
}

func TestHelp(t *testing.T) {
	text := invoke(t, 0, "", nil)
	if !strings.Contains(text, "Examples") || json.Valid([]byte(text)) {
		t.Fatal(text)
	}
	for _, arg := range []string{"-h", "--help", "help"} {
		if other := invoke(t, 0, "", nil, arg); other != text {
			t.Fatal(other)
		}
	}
	if !strings.Contains(invoke(t, 0, "", nil, "get", "--help"), "--dry-run") {
		t.Fatal("missing get flags")
	}
	for _, args := range [][]string{{"--json"}, {"--help", "--json"}, {"get", "--help", "--json"}} {
		var result struct{ Usage []string }
		if json.Unmarshal([]byte(invoke(t, 0, "", nil, args...)), &result) != nil || len(result.Usage) == 0 {
			t.Fatal(args)
		}
	}
}

func TestRoutes(t *testing.T) {
	cases := []struct{ name, field, params string }{
		{"ranked/account-ranks", "modes", `{"accountId":"epic"}`},
		{"ranked/modes", "modes", `{}`},
		{"accounts/lookup-by-account-id-bulk", "accounts", `{"accountIds":["epic"]}`},
		{"accounts/lookup-by-display-name", "accounts", `{"displayName":"Ninja"}`},
		{"affiliates/by-slug", "affiliate", `{"slug":"ninja"}`},
		{"aes", "version", `{}`},
		{"news", "news", `{}`},
		{"cosmetics", "cosmetics", `{}`},
		{"cosmetics/upcoming", "cosmetics", `{}`},
		{"cosmetics/search", "cosmetics", `{}`},
		{"cosmetics/sets", "sets", `{}`},
		{"cosmetics/banners", "banners", `{}`},
		{"weapons", "weapons", `{}`},
		{"augments", "augments", `{}`},
		{"maps", "maps", `{}`},
		{"quests", "questBundles", `{}`},
		{"maps/mode", "map", `{"id":"br"}`},
		{"links/lookup", "link", `{"linkCode":"playlist_defaultsolo"}`},
		{"links/lookup-bulk", "links", `{"linkCodes":["solo","duo"]}`},
		{"discovery/surface", "discovery", `{}`},
		{"discovery/surface-page", "discoveryPage", `{"pageToken":"a+/b=&?#"}`},
		{"playlists", "playlists", `{}`},
		{"season-passes", "seasonPasses", `{}`},
		{"season-passes/battle-pass", "seasonPass", `{}`},
		{"season-passes/og-pass", "seasonPass", `{}`},
		{"season-passes/festival-pass", "seasonPass", `{}`},
		{"season-passes/lego-pass", "seasonPass", `{}`},
		{"shop/item-shop", "offers", `{}`},
		{"shop/real-money-bundles", "offers", `{}`},
		{"shop/crew", "prices", `{}`},
		{"tournaments", "tournaments", `{}`},
		{"tournaments/leaderboard", "leaderboard", `{"leaderboardEventId":"epicgames_Bog_Official","leaderboardEventWindowId":"BOG_DAY1"}`},
		{"stats/account", "groupedStats", `{"accountId":"epic"}`},
	}
	var list struct{ Operations []operation }
	if json.Unmarshal([]byte(invoke(t, 0, "", nil, "list")), &list) != nil || len(list.Operations) != 33 {
		t.Fatal("expected 33 operations")
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var op operation
			err := json.Unmarshal([]byte(invoke(t, 0, "", nil, "schema", tc.name)), &op)
			if err != nil || op.Name != tc.name || !slices.Contains(op.ResponseFields, tc.field) {
				t.Fatal(op, err)
			}
			var req struct{ Method, URL string }
			args := []string{"get", tc.name, "--params", "-", "--dry-run"}
			if err := json.Unmarshal([]byte(invoke(t, 0, tc.params, nil, args...)), &req); err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(req.URL)
			if err != nil || req.Method != "GET" || u.Scheme != "https" || u.Host != "fnapi.osirion.gg" || u.Path != "/v1/"+tc.name || u.Fragment != "" {
				t.Fatal(req)
			}
			var params object
			if err := json.Unmarshal([]byte(tc.params), &params); err != nil {
				t.Fatal(err)
			}
			if len(u.Query()) != len(params) {
				t.Fatal(u)
			}
			for key, value := range params {
				if !op.Parameters[key].Required {
					t.Fatal(key)
				}
				expected := fmt.Sprint(value)
				if arr, ok := value.([]any); ok {
					expected = strings.ReplaceAll(strings.Trim(fmt.Sprint(arr), "[]"), " ", ",")
				}
				if u.Query().Get(key) != expected {
					t.Fatal(u)
				}
				delete(params, key)
				missing, _ := json.Marshal(params)
				invoke(t, 2, string(missing), nil, args...)
				params[key] = value
			}
			params["unknown"] = true
			bad, _ := json.Marshal(params)
			invoke(t, 2, string(bad), nil, args...)
		})
	}
}

func TestValidation(t *testing.T) {
	for _, args := range [][]string{{"get"}, {"get", "../news"}, {"schema", "constructor"}, {"list", "extra"}, {"list", "--dry-run"}, {"get", "news", "--bad"}, {"get", "news", "--params"}, {"get", "news", "--select", "data..id"}, {"get", "news", "--fields", "a,"}} {
		invoke(t, 2, "", nil, args...)
	}
	for _, limit := range []string{"-1", "1.5", "Infinity", "9007199254740992", ""} {
		invoke(t, 2, "", nil, "get", "news", "--limit="+limit)
	}
	for _, raw := range []string{"", "{", "[]", "null", "true", "1", `"it"`, `{"__proto__":{}}`, `{"lang":"xx"}`, `{"linkCode":"abc"}`, `{"mode":"br","linkCode":"abc"}`} {
		invoke(t, 2, raw, nil, "get", "news", "--params", "-")
	}
	for _, tc := range []struct {
		name, params string
		code         int
	}{
		{"discovery/surface", `{"surfaceType":"PLAYER_PAGE"}`, 2},
		{"discovery/surface", `{"surfaceType":"PLAYER_PAGE","playerPageId":"epic"}`, 0},
		{"news", `{"mode":"creative","linkCode":"abc"}`, 0},
		{"cosmetics/search", `{"name":[]}`, 2}, {"cosmetics/search", `{"name":["ok",""]}`, 2},
		{"cosmetics/search", `{"hasVariants":"false"}`, 2},
		{"affiliates/by-slug", `{"slug":"foo..bar"}`, 2},
		{"stats/account", `{"accountId":"abc"}`, 2},
		{"maps/mode", `{"id":"../br"}`, 2},
		{"links/lookup-bulk", `{"linkCodes":["?"]}`, 2},
	} {
		invoke(t, tc.code, "", nil, "get", tc.name, "--dry-run", "--params", tc.params)
	}
	for _, page := range []string{"0", "100", "-1", "101", "0.1", `"1"`, "null"} {
		code := 2
		if page == "0" || page == "100" {
			code = 0
		}
		invoke(t, code, "", nil, "get", "tournaments/leaderboard", "--dry-run", "--params", `{"leaderboardEventId":"a","leaderboardEventWindowId":"b","page":`+page+"}")
	}
}

func TestBinary(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "osirion")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	cmd := exec.Command(bin, "get", "news", "--params", "-", "--dry-run")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(`{"lang":"it"}`)
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != `{"method":"GET","url":"https://fnapi.osirion.gg/v1/news?lang=it"}` {
		t.Fatal(string(out), err)
	}
}

func reply(status int, body string) roundTrip {
	return func(r *http.Request) (*http.Response, error) {
		headers := http.Header{}
		if status == 302 {
			headers.Set("Location", "https://example.org")
		}
		if status == 429 && body != "" {
			headers.Set("Retry-After", "10")
		}
		return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

func TestHTTP(t *testing.T) {
	for _, body := range []string{"html", "null", "[]", "{}", `"ok"`, `{"success":"true"}`, `{"success":false}`, `{"success":tr`, `{"success":1}`, `{"success":true}{}`} {
		invoke(t, 3, "", reply(200, body), "get", "news")
	}
	for _, status := range []int{204, 302, 404, 500, 429} {
		code := 3
		if status == 429 {
			code = 4
		}
		out := invoke(t, code, "", reply(status, ""), "get", "news")
		if status != 204 && !strings.Contains(out, fmt.Sprintf(`"status":%d`, status)) {
			t.Fatal(out)
		}
	}
	limited := invoke(t, 4, "", reply(429, "busy"), "get", "news")
	if !strings.Contains(limited, `"retryAfter":"10"`) {
		t.Fatal(limited)
	}
	bad := invoke(t, 3, "", reply(404, `{"success":false,"errorCode":"NOT_FOUND","errorMessage":"No data"}`), "get", "news")
	if !strings.Contains(bad, "NOT_FOUND") || !strings.Contains(bad, "No data") {
		t.Fatal(bad)
	}
	invoke(t, 5, "", func(r *http.Request) (*http.Response, error) {
		if _, ok := r.Context().Deadline(); !ok {
			t.Fatal("missing timeout")
		}
		return nil, context.DeadlineExceeded
	}, "get", "news")
}

func TestProjection(t *testing.T) {
	const body = `{"success":true,"modes":[{"title":"","active":false,"score":0,"note":null},{"title":"next"}]}`
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, body},
		{[]string{"--select", "modes.0.note"}, `{"data":null}`},
		{[]string{"--select", "modes", "--limit", "0"}, `{"data":[]}`},
		{[]string{"--select", "modes", "--limit", "1", "--fields", "score"}, `{"data":[{"score":0}]}`},
		{[]string{"--select", "modes.0", "--fields", "title,active,score,note"}, `{"data":{"title":"","active":false,"score":0,"note":null}}`},
		{[]string{"--select", "modes", "--fields", "score"}, ""},
		{[]string{"--select", "modes.2"}, ""},
		{[]string{"--select", "modes.0.constructor"}, ""},
		{[]string{"--select", "modes.0", "--limit", "1"}, ""},
	} {
		code := 0
		if tc.want == "" {
			code = 2
		}
		out := invoke(t, code, "", reply(200, body), append([]string{"get", "ranked/modes"}, tc.args...)...)
		if code == 0 {
			var got, want any
			if json.Unmarshal([]byte(out), &got) != nil || json.Unmarshal([]byte(tc.want), &want) != nil || !reflect.DeepEqual(got, want) {
				t.Fatal(out)
			}
		}
	}
}

func TestMultiValueQueries(t *testing.T) {
	out := invoke(t, 0, "", nil, "get", "cosmetics/search", "--dry-run", "--params", `{"name":["A & B","C"],"hasVariants":false}`)
	if !strings.Contains(out, "hasVariants=false&name=A+%26+B&name=C") {
		t.Fatal(out)
	}
	for _, tc := range []struct {
		name, key string
		max       int
	}{
		{"links/lookup-bulk", "linkCodes", 25},
		{"accounts/lookup-by-account-id-bulk", "accountIds", 100},
	} {
		ids := make([]string, tc.max)
		for i := range ids {
			ids[i] = fmt.Sprintf("%032d", i)
		}
		payload, _ := json.Marshal(object{tc.key: ids})
		out := invoke(t, 0, string(payload), nil, "get", tc.name, "--params", "-", "--dry-run")
		if !strings.Contains(out, strings.Join(ids, "%2C")) {
			t.Fatal(out)
		}
		for _, bad := range []any{[]string{}, ids[0], append(ids, ids[0]), []any{nil}} {
			payload, _ := json.Marshal(object{tc.key: bad})
			invoke(t, 2, string(payload), nil, "get", tc.name, "--params", "-", "--dry-run")
		}
	}
}

func TestUnicodeLength(t *testing.T) {
	for length, code := range map[int]int{32: 0, 33: 2} {
		name := strings.Repeat("🌍", length)
		payload, _ := json.Marshal(object{"displayName": name})
		out := invoke(t, code, string(payload), nil, "get", "accounts/lookup-by-display-name", "--params", "-", "--dry-run")
		if code == 0 && !strings.Contains(out, url.QueryEscape(name)) {
			t.Fatal(out)
		}
	}
}
