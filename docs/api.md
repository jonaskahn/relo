# Management API Conventions

**Accounts can be manually ordered within a connection.** `PUT
/api/v1/connections/{id}/account-order` accepts `{"account_ids": ["first", "second"]}`
with every live account of that connection exactly once, including paused accounts.
Duplicate, missing, foreign, unknown, or deleted accounts return `400
invalid_account_order` without saving anything; a missing connection returns 404.
The order and `pool_strategy: "manual-order"` are committed atomically and the
updated connection is returned. Account reads include nullable, one-based
`order_position`; null means the account has no saved position. New accounts
follow positioned accounts in insertion order. Switching strategy preserves the
saved order. Existing eligible conversation pins and in-flight requests are not
moved; new conversations use the first eligible account, with normal retries,
model eligibility, cooldowns, and failover.

The management API lives under `/api/v1` and is read by the console, the tray
app, and scripts.

**Claude proxy bindings include automatic defaults.** The Claude Code and Desktop
integration `bindings` reads return `automatic`, explicit `bindings`, and every
known native model in `official`. Each official row includes nullable
`default_target` and `effective_target`, plus a routing `reason`. Writes accept
`automatic`, `set`, and `remove`. A target with `kind: "native"` explicitly keeps
that model on the client's native Claude connection; removing the override restores
automatic matching. Automatic matches use enabled, configured Claude.ai connections
in catalog order and match normalized model identifiers, never just a family.
Temporary account cooldowns do not release an automatic mapping to native Claude.
Legacy version-one binding documents retain automatic routing off; integrations
without a saved binding document default to on. Proxy pickers omit direct Claude.ai
duplicates while keeping native entries, other connections, and named routes.

**The resources are `connections`, `routes`, `clients/keys`, and
`activity`**; `accounts`, `models`, `modelsdev`, `catalog`, `templates`,
`settings`, `status`, and `doctor` answer on paths of their own. `POST
/api/v1/catalog/refresh` is the one update the console offers: it downloads
the catalog and reads every connected provider's model list again.

**JSON fields are snake_case.** Timestamps are RFC 3339 UTC strings. Money is
an integer number of USD micros per million tokens.

**A collection answers with `{"items": [...]}`**, plus `next_cursor` when the
read is paginated. A write answers with the object it changed.

**`DELETE /api/v1/models/{provider}/{model}` removes one model from a connection, including a model the provider lists.** A refresh of that connection reads the provider list again and adds a listed model back. A group, including an automatic route to the same model id, blocks deletion until it no longer names the model.

**Errors carry a stable code and a localized message:**

```json
{ "error": { "code": "not_found", "message": "no such connection" } }
```

The code never changes; the message is rendered from the catalogs in the
language the request asked for, falling back to the operator's language.

**Every write needs `X-CSRF-Token`** matching the `relo_csrf` cookie, and a
request body is a single JSON object of at most 1 MiB with no unknown fields.

**`server` owns the API wire shape.** Application use cases return typed
results without management API JSON tags; handlers map them to request and
response DTOs, choose HTTP status codes, and write error envelopes. Adding a
domain field does not expose it on the API until the handler maps it.

**Free availability is reported where a picker chooses a connection.** Each
`GET /api/v1/templates` item carries `free_models`, and every connection from
`GET /api/v1/connections` (or its detail read) carries
`counts.free_models`. Probe models carry `is_free`. These counts cover
conversational models only. The values are derived; they do not add config
fields or stored rows.

**Connections carry their curated dashboard.** Every `GET /api/v1/connections`
item, its detail read, and each `GET /api/v1/templates` item carries
`dashboard_url`. The value comes from the curated template, so an unknown,
custom, or local connection reports an empty string and a changed curated URL
applies without a migration.

**Activity request rows carry routing history.** `GET /api/v1/activity/requests`
accepts a `group` query parameter and returns `GroupID`, `Attempts`, and
`Retried` on each row. The group filter reads retained request rows; archived
daily totals have no group dimension and refuse the filter.

**The daemon log can be exported.** `GET /api/v1/logs/daemon/export` streams a
ZIP containing the current `daemon.log` as `relo-daemon-log-<UTC timestamp>.zip`.

**The event stream is long-lived.** `GET
/api/v1/events/logs,quota,status` stays open for as long as the console is
visible. A browser allows about six HTTP/1.1 connections per origin, so every
open stream counts against the same pool as the console's bundles and API
reads. Keep one stream per browser, close it while the tab is hidden, and do
not open one per tab. Outside debugging, leave `[system.logging] traffic` at
`false`: `true` writes every agent and provider exchange in full and can grow
the traffic log by gigabytes per day. The traffic log follows the Retention
budget: its whole daily files age out by `usage_days` and the folder is pruned
oldest-first to `max_bytes`, while `max_events` stays database-only. The
database capture beside each request keeps the first and last 4 KiB of provider
bodies over 8 KiB, and the first and last 8 KiB of agent bodies over 16 KiB; the request detail reads the whole body back from the traffic log
when that file still holds the request.

**The doctor reports the traffic log.** `GET /api/v1/doctor` includes a
`Traffic log` check. It passes and says the log is off when the switch is off;
when on, it reports today's file size and the retained total, warns above
1 GiB, and fails only when those sizes cannot be read.

**Two free refusals are stable.** A probe or commit that would create a second
keyless free connection answers `409 free_connection_exists` and writes
nothing. Inference that reaches a configured free connection while the opt-in is
off answers `403 free_connections_disabled`; the OpenAI-compatible and Responses
surfaces use the management error envelope, while Anthropic uses
`permission_error` and the same localized message. A route may skip that member
and continue to a paid one.

**Provider-error reports exclude agent captures.** GET
/api/v1/activity/requests/{id}/provider-report reads SQLite only, not the traffic
log. Here {id} is the numeric activity event ID. It returns request_id,
relo_version, generated_at (RFC 3339 UTC), and attempts, ordered by ordinal.
Only attempts with a captured provider response status ≥ 400 are included. Each
attempt carries ordinal, provider, model, status, duration_ms, and its
stored request and response if available. Messages carry headers, body,
body_bytes (the exported UTF-8 byte count), and truncated; requests also carry
method and url, and responses carry status. Headers and credential fields
are masked again, URL queries and user info are removed, and each body is cut
to 4 KiB head + 4 KiB tail before redaction. Stored truncation is preserved.
Account identities and all agent messages are excluded. No captured provider
error returns 404 not_found; a nonnumeric ID returns 400 bad_request.
The response is Cache-Control: no-store. The console copies and downloads the
exchange locally; only a short summary goes into a GitHub issue URL. The user
reviews and pastes or attaches the exchange; Relo never submits it.

### Hourly quota account switching

Connection reads include quota_switch_percent (60, 75, 80, 90, 95 or 100)
and quota_soft_limit_action (continue or stop). PATCH /api/v1/connections/{id}
accepts either field independently; omission preserves the stored choice, while
null and unsupported values are rejected. Defaults are 100 and continue. These
are connection records in SQLite, not startup settings.

100 preserves existing selection. Lower thresholds filter accounts using the
fullest live, non-monetary, non-sub-pool allowance with a known duration shorter
than 24 hours. At least two connected accounts are required. Missing hourly data
remains eligible. Continue relaxes the soft filter when all otherwise eligible
accounts reach it; stop skips the connection without failing or cooling accounts.
A direct refusal is HTTP 429 quota_soft_limit_reached (Messages uses
rate_limit_error); routes may fall back and retain their route-exhaustion envelope.
No retry time is promised. In-flight requests are not cancelled.
