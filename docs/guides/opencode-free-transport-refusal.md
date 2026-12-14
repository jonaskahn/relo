# OpenCode free lane: refusal attribution

Investigation record for the branch `investigate/opencode-free-gate`.

**Status: the original conclusion in this file was wrong and is retracted.** It
claimed that a TLS-terminating proxy caused the gateway's refusal. A later
control shows the proxy is not the cause, and that conclusion must not be cited.

## What is measured

The gateway serves two kinds of caller differently:

| Caller                                     | `POST /chat/completions` | `GET /models` |
|--------------------------------------------|--------------------------|---------------|
| Official `opencode` CLI (v2.5.1)           | served                   | 200           |
| `curl`, minimal body                       | `429 FreeUsageLimitError`| 200           |
| `curl`, official user agent and headers    | `429 FreeUsageLimitError`| 200           |
| `curl`, gzip body, stream, `<env>` block   | `429 FreeUsageLimitError`| 200           |
| Relo's uTLS transport (`OpenCodeTransport`) | `429 FreeUsageLimitError`| 200           |
| Relo's free lane, end to end               | `429 FreeUsageLimitError`| —             |

The official CLI succeeds on `big-pickle` and on `nemotron-3.5-super-vl-free`
while the other callers are refused, within the same session window.

## What this rules out

Each of these was varied in isolation, with the refusal unchanged:

- **The request body.** Minimal, streamed, gzipped, and `<env>`-bearing bodies
  are refused identically.
- **The headers.** The official user agent (`opencode/latest/2.5.1/cli`) and the
  full `x-opencode-*` identity set are refused identically.
- **Relo's TLS profile.** Its own `OpenCodeTransport` uTLS handshake is refused.
- **The proxy path.** `curl` through mitmproxy and `curl` direct return the same
  429, so a proxy does not cause the refusal.

## The retracted claim

The earlier record measured the client over three paths and reported direct 3/3
served, opaque tunnel 3/3 served, mitmproxy 0/3 served. It attributed the
difference to TLS interception.

The control that retracts it: `curl`, which the gateway always refuses, returns
the same 429 through mitmproxy as it does directly. The proxy therefore does not
change the outcome, and the mitmproxy failures were the client's own refusal
surfacing, not a consequence of interception.

The tunnel samples remain valid evidence that end-to-end TLS is not itself
required — but not that interception is forbidden.

## What is not identified

The distinguishing property of the official CLI is **not** in the categories
measured above. It is something the CLI carries or does that a plain client does
not. Candidates that remain open and untested:

- A credential from the CLI's own store (`~/.local/share/opencode/`), sent as a
  header or body field rather than `Bearer public`.
- A request signature or attestation.
- Prior session establishment through another endpoint.

## Why the remaining question is unresolved

Every native capture path is blocked in this environment, so the served request
cannot be observed:

- `tcpdump` and `/dev/bpf0` are root-only; the shell has no sudo.
- Bun ignores `SSLKEYLOGFILE`, so a keylog-based TLS decrypt is unavailable.
- mitmproxy can intercept, but interception leaves the outcome unchanged for
  every non-CLI caller, so it captures refusals rather than a served request.

The only instrument that could reveal the served request is the one that cannot
be used without changing what is being measured.

## The reportable defect

Independent of what the distinguishing property turns out to be, a client that
sends a syntactically valid request to a documented endpoint receives a
`FreeUsageLimitError` stating an exhausted allowance. The account has allowance:
the same model is served moments earlier and later. The error names a cause that
is not the actual one, and offers no path to diagnose it.

That is the finding worth reporting. It does not require knowing the gate, and it
does not depend on anything in the sections above.

## Reproducing

```sh
# Served
opencode --standalone run --archived --model opencode/big-pickle --format json "Reply with exactly PROBE_OK."

# Refused, same model, same moment
curl -s -X POST https://opencode.ai/inference/openai/v1/chat/completions \
  -H 'Content-Type: application/json' -H 'Authorization: Bearer public' \
  -d '{"model":"big-pickle","stream":false,"messages":[{"role":"user","content":"hi"}]}'
```
