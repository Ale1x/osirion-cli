# Osirion CLI and the Fortnite API

Osirion CLI exposes all 33 GET operations in the Osirion Fortnite API v0.5.30 specification. Each command uses the API path after `/v1/` and keeps the original query parameter names. For example, `osirion get ranked/modes` calls `GET /v1/ranked/modes`. [Osirion API reference](https://fnapi.osirion.gg/)

## From discovery to a request

The CLI embeds a catalog generated from the OpenAPI specification. The first three commands below run offline. The last one fetches ranked modes and returns a single mode name.

```sh
osirion list
osirion schema ranked/modes
osirion get ranked/modes -p lang=en --dry-run
osirion get ranked/modes -p lang=en --select modes --limit 1 --fields modeName --json
```

In a terminal, the CLI shows tables and previews up to ten rows per list. Pipes, redirects and `--json` return structured data. Selecting fields reduces how much text an agent needs to process. The CLI applies selection after downloading the full response.

## Query conventions

| Operation | How the CLI handles input |
| --- | --- |
| `accounts/lookup-by-display-name` | Read the returned `accounts` array to obtain IDs for account stats and ranks. The API marks the top-level `accountId` and `accountDetails` fields as deprecated. |
| `accounts/lookup-by-account-id-bulk` | Join up to 100 account IDs with commas. |
| `links/lookup-bulk` | Join up to 25 link codes with commas. |
| `cosmetics/search` | Repeat the query key for each filter value, such as `-p name=Peely -p name=Fishstick`. |
| `discovery/surface` | Require `playerPageId` when `surfaceType=PLAYER_PAGE`. |
| `news` | Accept `linkCode` only with `mode=creative`. |

## Pagination, quotas and errors

Each live invocation requests one page. For tournament leaderboards, pass an integer `page` from 0 to 100. For discovery, pass the next page token to `discovery/surface-page` as `pageToken`.

The public beta specifies 50 requests per minute for account operations, 60 for tournament leaderboards and 100 for other operations. The CLI uses a 30-second timeout and leaves retry timing to the caller. [Osirion OpenAPI specification](https://fnapi.osirion.gg/openapi.json)

In JSON mode, errors go to stderr. The CLI preserves the API error code in `error.apiCode` and its message in `error.message` when available. HTTP 429 maps to exit code 4 and exposes the server's `Retry-After` header as `error.retryAfter`. [CLI exit codes](../README.md#requests-and-errors)
