# Osirion CLI

Query all 33 read-only operations in the [Osirion Fortnite API](https://fnapi.osirion.gg/) from a terminal or an AI agent. This unofficial Go client embeds the API catalog so you can explore operations and preview requests offline.

## Installation

### macOS with Homebrew

Homebrew selects the prebuilt binary for Apple Silicon or Intel.

```sh
brew install Ale1x/tap/osirion
osirion --version
```

For upgrades, run `brew update` followed by `brew upgrade osirion`. The [Homebrew formula](https://github.com/Ale1x/homebrew-tap/blob/main/Formula/osirion.rb) verifies the archive checksum.

### Linux

The [shell installer](https://gist.github.com/Ale1x/392bc96ea9c9137a1df040d3aa3c076b) detects x86-64 or ARM64, verifies SHA-256 and installs to `~/.local/bin`. It uses `tar`, `mktemp`, `sha256sum` and either `curl` or `wget`.

```sh
curl -fsSL https://gist.githubusercontent.com/Ale1x/392bc96ea9c9137a1df040d3aa3c076b/raw/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"
osirion --version
```

Set `OSIRION_INSTALL_DIR` to choose another directory. To install manually, download the matching archive and `checksums.txt` from [GitHub Releases](https://github.com/Ale1x/osirion-cli/releases/latest).

### Build from source

Build from this directory with Go 1.23 or later. Make sure `~/.local/bin` is on your PATH. The installed binary runs on its own.

```sh
GOBIN="$HOME/.local/bin" go install .
osirion
```

## Explore from a terminal

```sh
osirion list
osirion schema cosmetics/search
osirion get cosmetics/search -p name=Peely -p matchType=exact
osirion get news -p lang=en
osirion get ranked/modes --select modes --limit 3 --fields modeName,rankingType
```

Run `osirion get` for examples. Use the operation name shown by `list`, which is the path after `/v1/`. Pass each parameter with `-p key=value`. For array parameters, repeat the key, as in `-p name=Peely -p name=Fishstick`.

The terminal shows a selection of fields and previews up to 10 rows per list. Use `--select` to choose a list, `--limit` to set the number of rows and `--fields` to choose columns. Use `--human` to keep the table when piping to a pager.

## Automate with JSON

Pipes and file redirects receive JSON automatically. Use `--json` to request it explicitly, including in an agent's pseudo-terminal. Run `osirion --json` for machine-readable help.

```sh
osirion list --json
osirion schema cosmetics/search --json
osirion get cosmetics/search --params '{"name":"Peely","matchType":"exact"}' --dry-run --json
osirion get cosmetics/search --params '{"name":"Peely","matchType":"exact"}' \
  --select cosmetics --limit 1 --fields id,name --json
osirion get ranked/modes --params - --select modes --limit 2 --fields modeName --json <<'JSON'
{"lang":"en"}
JSON
```

Choose either `-p` or `--params` per invocation. Use JSON arrays for bulk queries and repeated filters. The CLI validates parameters before sending a request. With `--dry-run` it returns the method and URL offline.

JSON output contains the full API response by default. Selection options wrap the result in `{"data":…}`. The CLI first follows the dotted path (for example `modes.0.seasons`), then limits the array and projects the requested fields. A missing field raises an error. Selection reduces the text passed to an agent after download. Treat remote text as external data.

## Requests and errors

Each query makes one request with a 30-second timeout. For tournament leaderboards, set `page` from 0 to 100. For `discovery/surface-page`, pass `pageToken`. The public beta specifies 50 requests per minute for account operations, 60 for tournament leaderboards and 100 for other operations. [Osirion OpenAPI](https://fnapi.osirion.gg/openapi.json)

| Exit | Meaning |
| --- | --- |
| 0 | Result or help on stdout |
| 2 | Invalid command, parameters or selection |
| 3 | HTTP error, API failure or invalid response |
| 4 | Rate limit reached. Honor `error.retryAfter` when provided |
| 5 | Timeout or network failure |

Errors go to stderr. In JSON mode an example is `{"error":{"code":2,"message":"Missing parameter accountId"}}`.

## Development

Cobra handles commands, gojsonschema validates parameters and go-pretty renders tables. Run `go test ./...` for offline tests, including a binary smoke test. Run `go generate ./...` to refresh the embedded catalog from OpenAPI with GJSON. Review the diff and rebuild after updates.

[Research](docs/research.md) · [Specification](.scratch/osirion/spec.md) · [Tickets](.scratch/osirion/issues)
