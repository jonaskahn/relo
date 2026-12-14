# OpenCode free lane: when a request passes and when it fails

Every gate a request to the `opencode-free` connection passes through, in the
order the daemon walks them. A request passes only when every gate holds; the
first gate that refuses decides the client's answer.

Sources: `daemon/internal/server/inference.go`,
`daemon/internal/server/relay_request.go`,
`daemon/internal/adapters/upstream/relay.go`,
`daemon/internal/adapters/wire/opencode.go`,
`daemon/internal/adapters/templates/opencode_free.go`.

## Gates, in order

| # | Gate                     | Passes when                                                        | Refuses with                                     | Decided in                    |
|---|--------------------------|--------------------------------------------------------------------|--------------------------------------------------|-------------------------------|
| 1 | Connection visible       | `[connections] free` is on                                         | model is absent from `/v1/models`                | `free_connections.go`         |
| 2 | Consent                  | operator accepted the free notice                                  | `403 free_connections_disabled`                  | `freeConsentBlocked`          |
| 3 | Request shape            | reasoning effort parses                                            | `400` bad request                                | `refuseUnknownEffort`         |
| 4 | Routing                  | a candidate resolves                                               | unrouted refusal                                 | `relayUnrouted`               |
| 5 | Model cooldown           | model not parked after a total failure                             | next member, or cooling refusal                  | `blockedMember`               |
| 6 | Outbound validation      | tools/vision declared, prompt within window                        | `400` unsupported feature, context limit         | `validateOutboundRequest`     |
| 7 | Upstream answer          | `2xx` carrying token usage                                         | see failure table                                | `relayRejection`, `relay.go`  |

## What Relo rewrites so the request passes

These run before gate 7. They describe the current compatibility layer, not a
guarantee about the gateway.

| Rewrite                    | Rule                                                    | Why                                   |
|----------------------------|---------------------------------------------------------|---------------------------------------|
| Tool declarations          | trimmed to 128, conversation-seeded                     | gateway refuses more                  |
| Tool names                 | aliased when longer than 64 characters                  | gateway refuses the name              |
| JSON Schema                | rejected keywords dropped                               | gateway validates the schema          |
| Output ceiling             | stated value below 16 raised to 16; zero left unset     | gateway refuses a lower floor         |
| Lane tools                 | `bash`, `glob`, `grep`, `read` added beside client tools | gateway expects them                  |
| System prompt              | `<env>` block appended when absent                      | gateway expects an environment        |
| Foreign identity           | leading agent claim and billing stamp replaced          | gateway refuses a foreign identity    |
| Session headers            | inbound values relayed; generated per lane when absent  | gateway expects the native shape      |
| Working directory          | inbound header, else the daemon's own                   | `<env>` needs a path                  |
| Non-streaming callers      | served by reassembling the stream                       | upstream only answers streams         |
| Transport                  | Bun-shaped uTLS profile, scoped to `opencode.ai`        | gateway distinguishes the transport   |

## Outcomes

### Pass

| Condition                                            | Signal                       |
|------------------------------------------------------|------------------------------|
| `2xx` with token usage                               | request recorded as served   |
| Model answered, connection marked served             | next turn pins the candidate |

### Fail

| Status | Code                        | Cause                                                                 | Recovery                        |
|--------|-----------------------------|-----------------------------------------------------------------------|---------------------------------|
| `403`  | `free_connections_disabled`  | free connections off, or consent not accepted                          | enable and accept the notice    |
| `429`  | `free_lane_refused`          | upstream sent `429` with `FreeUsageLimitError`                         | fails over to another member    |
| `429`  | `free_lane_exhausted`        | the lane is parked after a spent-allowance answer                       | wait out the recorded window    |
| `429`  | `account_exhausted`          | every account of the connection is rate limited                        | wait `Retry-After`             |
| `429`  | `empty_completion`           | `2xx` carrying no token usage at all                                   | retryable, not account health   |
| `400`  | unsupported feature          | tools or images the model does not declare                             | drop them, or use another model |
| `400`  | context limit                | estimated prompt past `MaxInput` or `ContextWindow`                    | shorten the conversation        |
| `502`  | `upstream_unavailable`       | upstream sent an unreadable body                                       | retry, then fail over           |
| `504`  | `upstream_timeout`           | body stalled past the call wait                                        | retry                           |
| `504`  | `header_timeout`             | no response headers within the call wait                               | retry                           |
| `503`  | `all_cooling`                | every configured proxy is cooling                                      | wait, or fix the proxy pool     |
| `407`  | proxy refusal                | the proxy itself demanded credentials                                  | fix the proxy entry             |

## The distinction that matters

`free_lane_refused` and `free_lane_exhausted` both surface as `429`, and the
difference is one condition: `freeLaneRefused` requires the upstream body's code
to be exactly `FreeUsageLimitError`. Relo does not treat that code as proof of a
spent allowance — `relay.go` records that it cannot tell a spent allowance from
a refused request without a control, so the lane is **not** parked and the
request fails over.

`free_lane_exhausted` is written when a lane **is** parked, which happens when a
`429` reaches the walk without that code. The observed 3/3 refusals in
`opencode-free-transport-refusal.md` carry `FreeUsageLimitError`, so they take
the refusal path, not the exhausted path.

## Reproducing a refusal

```sh
node scripts/capture.mjs run --port 18089 -- \
  opencode --standalone run --archived --model opencode/big-pickle --format json "Reply with exactly SAMPLE_OK."
```

A refusal appears as `429 FreeUsageLimitError` in the capture. Compare against a
direct run of the same command to see whether the path or the account changed.
