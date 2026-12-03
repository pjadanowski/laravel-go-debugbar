#!/usr/bin/env python3
"""A tiny stand-in for the Go side, for working on the toolbar alone.

  python3 devtools/make_fixtures.py        # once, writes devtools/fixtures/
  python3 devtools/fake_server.py 8765     # then open http://127.0.0.1:8765/

Serves /_debugbar/* from the fixtures (each served copy gets a fresh
ULID-like id), /vendor/debugbar/* from public/, and a demo page with the
snippet injected plus buttons that fire fetch/XHR calls carrying
X-Debugbar-Id. FAKE_DELAY_MS (default 120) delays the record endpoint.
"""
import copy
import json
import os
import random
import sys
import threading
import time
from datetime import datetime, timezone, timedelta
from http.server import ThreadingHTTPServer, BaseHTTPRequestHandler
from urllib.parse import urlparse, parse_qs

HERE = os.path.dirname(os.path.abspath(__file__))
PUBLIC = os.path.join(os.path.dirname(HERE), "public")
FIXTURES = os.path.join(HERE, "fixtures")
DELAY = float(os.environ.get("FAKE_DELAY_MS", "120")) / 1000.0
CROCKFORD = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

lock = threading.Lock()
templates = {}
history = []  # newest last: full records


def ulid(ms=None):
    ms = int(ms if ms is not None else time.time() * 1000)
    t = ""
    for _ in range(10):
        t = CROCKFORD[ms % 32] + t
        ms //= 32
    return t + "".join(random.choice(CROCKFORD) for _ in range(16))


def iso(dt):
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.") + "%03dZ" % (dt.microsecond // 1000)


def record(name, when=None):
    rec = copy.deepcopy(templates[name])
    when = when or datetime.now(timezone.utc)
    with lock:
        rec["id"] = ulid(when.timestamp() * 1000)
        rec["time"] = iso(when)
        hdrs = (rec.get("response") or {}).get("headers") or {}
        if "X-Debugbar-Id" in hdrs:
            hdrs["X-Debugbar-Id"] = [rec["id"]]
        history.append(rec)
    return rec


def summary(rec):
    def count(v):
        return len(v) if isinstance(v, list) else (v or 0)
    route = rec.get("route")
    return {
        "id": rec["id"], "time": rec.get("time"), "method": rec.get("method"), "path": rec.get("path"),
        "status": rec.get("status"), "duration_ms": rec.get("duration_ms"),
        "route": route.get("name", "") if isinstance(route, dict) else (route or ""),
        "kind": rec.get("kind"), "queries": count(rec.get("queries")), "query_ms": rec.get("query_ms"),
        "errors": count(rec.get("errors")), "logs": count(rec.get("logs")), "memory_bytes": rec.get("memory_bytes"),
    }


def load():
    for fn in sorted(os.listdir(FIXTURES)):
        if fn.endswith(".json"):
            with open(os.path.join(FIXTURES, fn), encoding="utf-8") as f:
                templates[fn[:-5]] = json.load(f)
    # some older history
    now = datetime.now(timezone.utc)
    for i, name in enumerate(["redirect", "sparse", "json", "error", "json", "partial"]):
        record(name, now - timedelta(minutes=12 - i, seconds=random.randint(0, 50)))


DEMO = open(os.path.join(HERE, "demo.html"), encoding="utf-8").read()
ACME = open(os.path.join(HERE, "acme.html"), encoding="utf-8").read()


class Handler(BaseHTTPRequestHandler):
    server_version = "fake-debugbar/0.1"

    def log_message(self, fmt, *args):
        sys.stderr.write("%s %s\n" % (self.command, self.path))

    def send(self, status, body=b"", ctype="application/json", headers=None):
        if isinstance(body, (dict, list)):
            body = json.dumps(body).encode()
        elif isinstance(body, str):
            body = body.encode()
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        for k, v in (headers or {}).items():
            self.send_header(k, v)
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def do_DELETE(self):
        if urlparse(self.path).path == "/_debugbar/requests":
            with lock:
                history.clear()
            self.send_response(204)
            self.end_headers()
            return
        self.send(405, {"error": "method not allowed"})

    def do_POST(self):
        self.route()

    def do_GET(self):
        self.route()

    def route(self):
        u = urlparse(self.path)
        p = u.path
        qs = parse_qs(u.query)
        if p == "/_debugbar/requests":
            limit = int((qs.get("limit") or ["50"])[0])
            after = (qs.get("after") or [""])[0]
            with lock:
                rows = [summary(r) for r in reversed(history) if not after or r["id"] > after][:limit]
            return self.send(200, {"requests": rows})
        if p.startswith("/_debugbar/requests/"):
            rid = p.rsplit("/", 1)[1]
            time.sleep(DELAY)
            with lock:
                rec = next((r for r in history if r["id"] == rid), None)
            if rec is None:
                return self.send(404, {"error": "not found"})
            return self.send(200, rec)
        if p.startswith("/vendor/debugbar/"):
            name = os.path.basename(p)
            path = os.path.join(PUBLIC, name)
            if not os.path.isfile(path):
                return self.send(404, "not found", "text/plain")
            ctype = "text/css" if name.endswith(".css") else "application/javascript"
            with open(path, "rb") as f:
                return self.send(200, f.read(), ctype + "; charset=utf-8")
        if p in ("/", "/admin/orders", "/dashboard/orders") and not self.headers.get("X-Inertia"):
            rec = record("page")
            # / is the test bench with hostile CSS; /admin/orders the neutral
            # "Acme Shop" page used for the README screenshots.
            html = (DEMO if p == "/" else ACME).replace(
                "</body>",
                '<link rel="stylesheet" href="/vendor/debugbar/debugbar.css">\n'
                '<script src="/vendor/debugbar/debugbar.js" data-id="%s" data-base="/_debugbar" defer></script>\n</body>' % rec["id"])
            return self.send(200, html, "text/html; charset=utf-8", {"X-Debugbar-Id": rec["id"]})
        if p in ("/admin/orders", "/dashboard/orders"):  # Inertia XHR visit or partial reload
            partial = self.headers.get("X-Inertia-Partial-Data")
            rec = record("partial" if partial else "inertia")
            body = {"component": rec["inertia"]["component"], "props": rec["inertia"]["props"], "url": rec["inertia"]["url"], "version": "9f2c1e7a"}
            return self.send(200, body, headers={"X-Debugbar-Id": rec["id"], "X-Inertia": "true", "Vary": "X-Inertia"})
        if p == "/api/notifications":
            rec = record("json")
            return self.send(200, {"data": [{"id": 1, "text": "New order #1043"}]}, headers={"X-Debugbar-Id": rec["id"]})
        if p in ("/admin/orders/1042/refund", "/dashboard/orders/1042/refund"):
            rec = record("error")
            return self.send(500, "<h1>500 Server Error</h1>", "text/html", {"X-Debugbar-Id": rec["id"]})
        if p == "/api/expired":
            return self.send(200, {"ok": True}, headers={"X-Debugbar-Id": ulid(0)})
        if p == "/api/sparse":
            rec = record("sparse")
            return self.send(404, {"error": "nope"}, headers={"X-Debugbar-Id": rec["id"]})
        if p == "/api/untracked":
            return self.send(200, {"ok": True})
        return self.send(404, "not found", "text/plain")


def main():
    port = int(sys.argv[1]) if len(sys.argv) > 1 else 8765
    load()
    srv = ThreadingHTTPServer(("127.0.0.1", port), Handler)
    print("fake debugbar server on http://127.0.0.1:%d/" % port, flush=True)
    srv.serve_forever()


if __name__ == "__main__":
    main()
