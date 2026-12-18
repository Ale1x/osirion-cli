# Osirion for people and agents

## Problem

Fortnite endpoints have different parameter and pagination conventions. Large responses can fill an agent's context or make a terminal hard to scan.

## Solution

Build a noninteractive Go CLI with Cobra and an embedded API catalog. Use readable terminal help, tables and ten-row previews. Return structured JSON when piped, redirected or invoked with `--json`. Support `--human` to force text. Report errors on stderr with stable exit codes.

## User stories

- Discover operations, inputs and response fields offline.
- Validate a query and inspect its URL before spending quota.
- Call all 33 GET endpoints and distinguish rate limits from other errors.
- Extract a small set of fields and records from a large response.

## Decisions

Use `list`, `schema` and `get` with paths relative to v1. Accept `-p key=value`, JSON via `--params` or stdin via `--params -`. Keep `--dry-run` local. Use a fixed HTTPS origin, a timeout and one page per call. JSON mode returns full results unless the caller uses `--select`, `--limit` or `--fields`.

## Testing

Check arguments, stdin, stdout, stderr and status codes through the CLI. Replace only HTTP transport for offline tests and verify public requests against the live service.

## Out of scope

Writes, automatic pagination and future credentials. The current beta is public.
