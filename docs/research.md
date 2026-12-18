# Designing an Osirion CLI for AI agents

## Tool design

An agent looking for a single ranked mode can spend most of its context reading season history. Targeted searches, field selection, pagination and small previews help keep responses useful. Keep readable labels alongside IDs that the next request needs. Anthropic reports a Slack tool example in which a concise response reduced token use from 206 to 72. [Anthropic, Writing effective tools for agents](https://www.anthropic.com/engineering/writing-tools-for-agents)

Consistent resource names reduce selection errors. Parameter descriptions should explain formats, conditional requirements and relationships between resources. Evaluate realistic multi-step tasks by measuring accuracy, token use, elapsed time, number of calls and tool errors. Include recovery from bad parameters and truncated results. [Anthropic tool design guidance](https://www.anthropic.com/engineering/writing-tools-for-agents)

## Lessons from Google Workspace CLI

- Google Workspace CLI builds commands from discovery documents and offers higher-level helpers such as `+triage` and `+agenda`. The two naming conventions let agents distinguish workflows from generated API methods. [CLI overview](https://github.com/googleworkspace/cli/blob/main/README.md) · [Contributor guidance](https://github.com/googleworkspace/cli/blob/main/AGENTS.md)
- On-demand schemas let agents load details for one method. A dry run lets callers inspect requests before execution. Structured stdout, separate diagnostic output and distinct exit codes simplify automation. [Google Workspace CLI](https://github.com/googleworkspace/cli)
- Streaming pages as NDJSON, limiting page counts and adding delays help bound resource use. The shared skill covers output formats, authentication and shell escaping. [Shared agent skill](https://github.com/googleworkspace/cli/blob/main/skills/gws-shared/SKILL.md) · [Google Workspace CLI guide](https://developers.google.com/workspace/guides/workspace-cli)

## Osirion API findings

The analyzed OpenAPI 3.0.3 document for API version 0.5.30 describes 33 GET endpoints, 17 tags and 146 schemas. All inputs are query parameters. The public beta describes a future `api_key` header and identifies latency as a bottleneck. Account operations have a quota of 50 requests per minute, tournament leaderboards 60 and other operations 100. [Osirion OpenAPI](https://fnapi.osirion.gg/openapi.json)

Successful responses include `success: true`. Error responses carry `success: false`, `errorCode` and `errorMessage`. The error codes cover validation failures, missing resources, rate limits and internal failures. [Osirion response schemas](https://fnapi.osirion.gg/openapi.json)

- Cosmetics, weapons, quests, maps, shop items and tournaments can return large nested collections. Cosmetics include variants, tags, asset URLs and shop history dating from 2025. [Catalog schemas](https://fnapi.osirion.gg/openapi.json)
- Account stats and ranks accept a 32-character lowercase hexadecimal account ID or `epic`. Resolve a display name through `accounts/lookup-by-display-name` and read the `accounts` array. The top-level `accountId` and `accountDetails` properties are deprecated. [Account schemas](https://fnapi.osirion.gg/openapi.json)
- Bulk account and island requests serialize up to 100 account IDs or 25 link codes as comma-separated values. Cosmetic search repeats query keys for multiple values. [Osirion query parameters](https://fnapi.osirion.gg/openapi.json) · [OpenAPI parameter serialization](https://spec.openapis.org/oas/v3.0.3#parameter-object)
- Discovery pages use `pageToken`. Leaderboards use `page` from 0 to 100, starting at 0. A player discovery page requires `playerPageId`. News accepts `linkCode` with `mode=creative`. The language parameter defaults to English. [Osirion OpenAPI](https://fnapi.osirion.gg/openapi.json)

## Application to Osirion CLI

Embed the catalog for offline discovery and preview. Let an agent find `ranked/modes`, inspect its parameters and extract a single mode name. Local selection reduces the text passed to the agent after the full HTTP transfer. Make a single request per invocation and expose Retry-After so the caller can manage its quota. In a terminal, show short tables and examples. For automation, provide stable JSON through pipes and an explicit format flag.
