#!/usr/bin/env node
// Opaque CONNECT tunnel. It relays TLS bytes without terminating them, so the
// upstream handshake stays end-to-end and the gateway sees the client's own
// transport. Per-connection facts are appended as JSONL for evidence.
//
// Usage: node scripts/tunnel-proxy.mjs [--port 18081] [--out path.jsonl]
//
// Deliberate simplification: plain HTTP proxy requests are refused rather
// than forwarded, so callers must keep loopback in NO_PROXY. A forwarding
// handler is the upgrade path if a plain-HTTP target ever needs capture.
import {createServer} from "node:http";
import {connect} from "node:net";
import {appendFileSync, mkdirSync} from "node:fs";
import {dirname} from "node:path";
import {randomUUID} from "node:crypto";

const args = process.argv.slice(2);
const opt = (name, fallback) => {
    const i = args.indexOf(name);
    return i >= 0 && i + 1 < args.length ? args[i + 1] : fallback;
};

const port = Number(opt("--port", 18081));
const out = opt("--out", "debugger/captures/tunnel.jsonl");

mkdirSync(dirname(out), {recursive: true, mode: 0o700});

const sink = (record) => appendFileSync(out, JSON.stringify(record) + "\n");

const server = createServer((req, res) => {
    res.writeHead(501, {"content-type": "text/plain"});
    res.end("tunnel-proxy: plain HTTP is not proxied; use HTTPS\n");
});

server.on("connect", (req, clientSocket, head) => {
    const [host, rawPort = "443"] = String(req.url).split(":");
    const targetPort = Number(rawPort);
    const id = randomUUID().slice(0, 8);
    const started = Date.now();
    let clientBytes = 0;
    let upstreamBytes = 0;
    let helloLength = 0;
    let helloNamesHost = null;
    let settled = false;

    const finish = (reason) => {
        if (settled) return;
        settled = true;
        sink({
            type: "connect-close", id, host, port: targetPort, reason,
            ms: Date.now() - started, clientBytes, upstreamBytes,
            helloLength, helloNamesHost, ts: new Date().toISOString(),
        });
    };

    sink({type: "connect-open", id, host, port: targetPort, ts: new Date().toISOString()});

    const upstream = connect(targetPort, host, () => {
        clientSocket.write("HTTP/1.1 200 Connection Established\r\n\r\n");
        if (head && head.length > 0) upstream.write(head);

        clientSocket.on("data", (chunk) => {
            if (helloLength === 0 && chunk.length > 0) {
                helloLength = chunk.length;
                helloNamesHost = chunk.includes(Buffer.from(host, "ascii"));
            }
            clientBytes += chunk.length;
        });
        upstream.on("data", (chunk) => {
            upstreamBytes += chunk.length;
        });

        clientSocket.pipe(upstream);
        upstream.pipe(clientSocket);

        upstream.on("close", () => {
            clientSocket.end();
            finish("upstream-closed");
        });
        clientSocket.on("close", () => {
            upstream.end();
            finish("client-closed");
        });
        upstream.on("error", (err) => finish("upstream-error: " + err.message));
        clientSocket.on("error", (err) => finish("client-error: " + err.message));
    });

    upstream.on("error", (err) => {
        sink({type: "connect-failed", id, host, port: targetPort, error: err.message, ts: new Date().toISOString()});
        try {
            clientSocket.end("HTTP/1.1 502 Bad Gateway\r\n\r\n");
        } catch {
        }
    });
});

server.listen(port, "127.0.0.1", () => {
    console.log(`tunnel-proxy: listening on 127.0.0.1:${port}, recording ${out}`);
});
