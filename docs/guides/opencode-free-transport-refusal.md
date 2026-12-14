# OpenCode free lane: transport-dependent refusal

Investigation record for the branch `investigate/opencode-free-gate`. It states
what was measured, what the measurement supports, and what it does not.

## Summary

The OpenCode free gateway answers `429 FreeUsageLimitError` to a request that
reaches it through a TLS-terminating proxy, and serves the same request when the
client connects directly. The body is identical in both paths. The variable that
changes is the transport, not the request text.

The refusal reports a usage limit. The same client, model, and prompt succeed
immediately before and after a refused sample, so the message does not describe
the client's actual allowance.

## Method

The installed OpenCode client (`opencode --standalone run --archived`) sent one
prompt to `opencode/big-pickle` over three paths, three times each, in this
order:

| Path    | Configuration                                                       |
|---------|---------------------------------------------------------------------|
| Direct  | No proxy variables                                                  |
| Tunnel  | `HTTPS_PROXY` at an opaque CONNECT relay (`scripts/tunnel-proxy.mjs`) |
| mitm    | `HTTPS_PROXY` at mitmproxy (`scripts/capture.mjs run`)               |

The tunnel relays TLS bytes without terminating them, so the client completes
its own handshake with the gateway. The mitmproxy path terminates TLS locally and
opens its own upstream connection.

Both proxy paths were measured with `NO_PROXY` cleared, so no request bypassed
the configured path.

## Results

| Path    | Samples | Served | Refused |
|---------|---------|--------|---------|
| Direct  | 3       | 3      | 0       |
| Tunnel  | 3       | 3      | 0       |
| mitm    | 3       | 0      | 3       |

Every refused sample returned:

```
HTTP/1.1 429 Too Many Requests
{"type":"error","error":{"type":"FreeUsageLimitError","message":"Free usage limit reached.
Free models work in OpenCode (https://opencode.ai); subscribe to OpenCode Go ...
"retryAfterMs": 3,892,000}
```

The clients that were served replied `SAMPLE_OK` with finish reason `stop`.

## Evidence

`debugger/captures/tunnel.jsonl` records six completed CONNECT sessions to
`opencode.ai:443`: all closed normally, with 11,700 to 36,494 bytes returned
upstream. The relay never failed a connection, so the tunnel path carried a real
exchange rather than a refused one.

`debugger/captures/capture-20261214-*.jsonl` holds the mitmproxy requests and
their 429 responses.

## What this supports

The gateway distinguishes these paths by something other than the request body.
A request through a TLS-terminating proxy is refused while the same request
directly served. Because the tunnel relays the client's own handshake end to end
and succeeds, the distinguishing signal is available to the gateway before the
request is read.

The refusal message is therefore misleading: it reports an exhausted usage limit
when the request was refused for its transport.

## What this does not establish

- **The exact signal is unidentified.** Candidates include TLS handshake
  characteristics, ALPN negotiation, certificate chain presentation, connection
  reuse, and source address. This measurement does not separate them.
- **The scope is not measured.** Only `opencode/big-pickle` was sampled, on one
  network, within one session window. Other models, networks, and accounts may
  behave differently.
- **No authorization defect is demonstrated.** Refusing traffic that arrives
  through an intercepting proxy is a policy choice, whatever its merits. This
  record does not claim that the policy is a vulnerability.
- **No bypass is provided or evaluated.** Nothing here identifies a value to add
  to a request to be served.

## Reportable finding

Suggested framing for the vendor: a client behind a TLS-terminating proxy
receives `FreeUsageLimitError`, which states a quota condition that is not true,
and offers no way to distinguish the two causes. The cost to a user is a
misdiagnosis: they may subscribe, wait for a reset that was never pending, or
discard a working configuration. Reproduction is the direct-versus-proxy
comparison above.

## Reproducing

```sh
# Tunnel path: records connections to debugger/captures/tunnel.jsonl
node scripts/tunnel-proxy.mjs --port 18081
HTTPS_PROXY=http://127.0.0.1:18081 NO_PROXY= \
  opencode --standalone run --archived --model opencode/big-pickle --format json "Reply with exactly SAMPLE_OK."

# Intercepted path
node scripts/capture.mjs run --port 18089 -- \
  opencode --standalone run --archived --model opencode/big-pickle --format json "Reply with exactly SAMPLE_OK."

# Direct baseline
opencode --standalone run --archived --model opencode/big-pickle --format json "Reply with exactly SAMPLE_OK."
```

Captured bodies contain local system prompts and tool declarations. Sanitize a
capture before sharing it outside this repository; `debugger/` is ignored by git.
