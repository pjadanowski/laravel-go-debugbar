#!/usr/bin/env python3
"""Writes realistic debugbar Record fixtures to devtools/fixtures/*.json.

The ids in the files are placeholders; fake_server.py gives every served copy
a fresh ULID-like id and time. Run: python3 devtools/make_fixtures.py
"""
import json
import os
import random

random.seed(7)
HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "fixtures")

SELLER = {"id": 7, "name": "Jane Cooper", "email": "jane@example.com"}


def q(sql, bindings, dur, start, source, conn="default", dup=None):
    return {"sql": sql, "bindings": bindings, "duration_ms": round(dur, 3), "start_ms": round(start, 3),
            "connection": conn, "source": source, "duplicate_of": dup}


def headers_page(inertia=False, partial=None):
    h = {
        "Accept": ["text/html, application/xhtml+xml"] if inertia else ["text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"],
        "Accept-Encoding": ["gzip, deflate, br"],
        "Accept-Language": ["en-US,en;q=0.9"],
        "Cookie": ["***"],
        "Host": ["localhost:8000"],
        "User-Agent": ["Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0 Safari/537.36"],
    }
    if inertia:
        h["X-Inertia"] = ["true"]
        h["X-Inertia-Version"] = ["9f2c1e7a"]
        h["X-Requested-With"] = ["XMLHttpRequest"]
    if partial:
        h["X-Inertia-Partial-Data"] = [partial]
        h["X-Inertia-Partial-Component"] = ["Orders/Index"]
    return h


def orders_props(status, n=15):
    first = ["Robert", "Esther", "Cameron", "Leslie", "Wade", "Brooklyn", "Jenny", "Guy", "Kristin", "Devon"]
    last = ["Fox", "Howard", "Williamson", "Alexander", "Warren", "Simmons", "Wilson", "Hawkins"]
    cities = ["Portland", "Austin", "Denver", "Chicago", "Boston", "Seattle"]
    products = [("Ceramic mug, 12 oz", 18.0), ("Linen apron", 34.0),
                ("Walnut serving board", 59.0), ("Stoneware vase", 72.0), ("Set of 4 coasters", 22.0)]
    orders = []
    for i in range(n):
        items = []
        for _ in range(random.randint(1, 3)):
            name, price = random.choice(products)
            qty = random.randint(1, 4)
            items.append({"id": random.randint(70000, 79999), "product_id": random.randint(500, 540), "name": name,
                          "quantity": qty, "unit_price": price, "total": round(qty * price, 2)})
        fn, ln = random.choice(first), random.choice(last)
        orders.append({
            "id": 1042 - i, "number": "#%d" % (1042 - i), "status": status,
            "placed_at": "2026-12-0%dT%02d:%02d:00Z" % (random.randint(1, 3), random.randint(8, 21), random.randint(0, 59)),
            "total": round(sum(x["total"] for x in items) + 6.99, 2), "currency": "USD",
            "customer": {"id": random.randint(3000, 3999), "name": f"{fn} {ln}", "email": f"{fn.lower()}.{ln.lower()}@example.com",
                         "phone": None if i % 4 == 0 else "+1 555-01%02d" % random.randint(0, 99)},
            "shipping": {"method": "UPS Ground" if i % 2 else "FedEx 2Day", "service_point": None,
                         "address": {"street": "%d Main Street" % (100 + i * 7), "city": random.choice(cities), "zip": "9%04d" % (i * 37)},
                         "tracking": None if status == "paid" else "1Z%010d" % random.randint(0, 10**9)},
            "items": items, "paid": True, "notes": "" if i % 3 else "Gift wrap, please.",
        })
    return {
        "auth": {"user": dict(SELLER, shop_id=12, roles=["admin"], avatar_url=None)},
        "flash": {"success": None, "error": None},
        "errors": {},
        "filters": {"status": status, "search": "", "sort": "-placed_at"},
        "orders": {"data": orders, "meta": {"current_page": 1, "per_page": 15, "total": 87, "last_page": 6},
                   "links": {"next": "/admin/orders?status=%s&page=2" % status, "prev": None}},
        "shop": {"id": 12, "name": "Acme Shop", "slug": "acme-shop", "currency": "USD",
                 "features": {"returns": True, "invoices": True, "bulk_labels": False}},
        "can": {"refund": True, "export": True, "print_labels": False},
    }


def page_record(kind="page", status_filter="paid"):
    queries = []
    t = 1.2
    src = "app/http/orders.go"

    def add(sql, b, d, source, dup=None, conn="default"):
        nonlocal t
        queries.append(q(sql, b, d, t, source, conn, dup))
        t += d + random.uniform(0.15, 0.6)

    add("select * from `sessions` where `id` = ? limit 1", ["Zk3pQ1vYw2tE8mBf0aXc"], 0.84, "app/middleware/session.go:41")
    t += 0.7  # routing happens here
    add("select * from `users` where `id` = ? and `deleted_at` is null limit 1", [7], 0.62, "app/middleware/auth.go:28")
    t += 0.6  # csrf + inertia middleware, then the handler starts
    add("select * from `shops` where `user_id` = ? limit 1", [7], 0.55, "app/http/shop.go:19")
    add("select `roles`.* from `roles` inner join `role_user` on `role_user`.`role_id` = `roles`.`id` where `role_user`.`user_id` = ?", [7], 0.91, "app/policies/order.go:33")
    add("select `value` from `settings` where `shop_id` = ? and `key` = ? limit 1", [12, "orders.per_page"], 0.38, "app/settings/settings.go:52")
    add("select `value` from `settings` where `shop_id` = ? and `key` = ? limit 1", [12, "orders.per_page"], 0.31, "app/settings/settings.go:52", dup=4)
    add("select count(*) as aggregate from `orders` where `shop_id` = ? and `status` = ?", [12, status_filter], 4.92, src + ":57")
    add("select `orders`.*, `customers`.`name` as `customer_name` from `orders` left join `customers` on `customers`.`id` = `orders`.`customer_id` where `orders`.`shop_id` = ? and `orders`.`status` = ? order by `placed_at` desc limit 15 offset 0",
        [12, status_filter], 61.7, src + ":64")
    add("select * from `order_items` where `order_id` in (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", list(range(1042, 1027, -1)), 2.41, src + ":71")
    for pid in [512, 518, 503, 527, 512, 531, 509, 540, 522, 515, 536, 506]:
        add("select * from `products` where `id` = ? limit 1", [pid], random.uniform(0.35, 0.95), "app/models/order_item.go:88")
    # the second lookup of product 512 is an exact duplicate
    queries[13]["duplicate_of"] = 9
    add("select * from `customers` where `id` in (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", [3011, 3045, 3102, 3177, 3203, 3261, 3302, 3388, 3409, 3477, 3512, 3590], 1.12, src + ":75")
    add("select * from `shops` where `user_id` = ? limit 1", [7], 0.47, "app/http/layout.go:22", dup=2)
    add("select `value` from `settings` where `shop_id` = ? and `key` = ? limit 1", [12, "orders.per_page"], 0.29, "app/settings/settings.go:52", dup=4)
    add("select * from `payments` where `order_id` in (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", list(range(1042, 1027, -1)), 1.8, src + ":80")
    add("select count(*) as aggregate from `notifications` where `notifiable_id` = ? and `read_at` is null", [7], 0.73, "app/http/layout.go:30")
    add("select `name`, `enabled` from `feature_flags` where `name` in (?, ?, ?)", ["bulk_labels", "invoices_v2", "new_checkout"], 0.44, "app/features/flags.go:17", conn="readonly")
    add("select * from \"audit\".\"exports\" where \"shop_id\" = $1 and \"created_at\" > $2 order by \"id\" desc", None, 2.06, "app/http/exports.go:40", conn="analytics")
    add("insert into `activity_log` (`user_id`, `action`, `subject`, `properties`, `created_at`) values (?, ?, ?, ?, ?)",
        [7, "orders.viewed", "shop:12", {"status": status_filter, "page": 1}, "2026-12-03 15:04:05"], 1.37, "app/activity/log.go:24")
    add("update `sessions` set `last_activity` = ?, `payload` = ? where `id` = ?", [1796310245, "YTozOntzOjY6Il90b2tlbiI7czo0MDoi...", "Zk3pQ1vYw2tE8mBf0aXc"], 0.96, "app/middleware/session.go:77")
    assert len(queries) == 30, len(queries)
    duplicates = [i for i, x in enumerate(queries) if x["duplicate_of"] is not None]
    nplus = [{"sql": "select * from `products` where `id` = ? limit 1", "count": 12,
              "total_ms": round(sum(x["duration_ms"] for x in queries[9:21]), 2), "source": "app/models/order_item.go:88"}]
    query_ms = round(sum(x["duration_ms"] for x in queries), 2)
    total = round(t + 48.6, 2)
    q0, q1, q2 = queries[0], queries[1], queries[2]
    q0e = q0["start_ms"] + q0["duration_ms"]
    q1e = q1["start_ms"] + q1["duration_ms"]
    render_s, render_e = t + 37.0, t + 46.6
    # db spans: proper depth under the handler on the page fixture; flat
    # (depth 1, relative to the request) on the inertia one, to exercise the
    # toolbar's time-based nesting.
    flat = kind == "inertia"

    def mw(name, d, s0, e0):
        return {"name": name, "kind": "middleware", "start_ms": round(s0, 3), "duration_ms": round(e0 - s0, 3), "depth": d,
                "attrs": {"middleware": name}}

    timeline = [
        {"name": "GET /admin/orders", "kind": "request", "start_ms": 0, "duration_ms": total, "depth": 0,
         "attrs": {"http.route": "/admin/orders", "http.status_code": 200}},
        mw("EncryptCookies", 1, 0.15, t + 47.7),
        mw("StartSession", 2, 0.3, t + 47.5),
        {"name": "routing GET /admin/orders → orders.index", "kind": "routing", "start_ms": round(q0e + 0.1, 3), "duration_ms": 0.42, "depth": 3,
         "attrs": {"route": "orders.index", "candidates": 214}},
        mw("auth.Authenticate", 3, q0e + 0.58, t + 47.2),
        mw("ValidateCSRFToken", 4, q1e + 0.05, t + 47.0),
        mw("inertia.Middleware", 5, q1e + 0.2, t + 46.8),
        {"name": "orders.Index", "kind": "handler", "start_ms": round(q2["start_ms"] - 0.1, 3), "duration_ms": round(render_s - 0.1 - (q2["start_ms"] - 0.1), 3), "depth": 6,
         "attrs": {"handler": "app/http/orders.Index"}},
        {"name": "render Seller/Orders/Index", "kind": "render", "start_ms": render_s, "duration_ms": round(render_e - render_s, 3), "depth": 6, "attrs": {"props.bytes": 18234}},
        {"name": "json encode props", "kind": "view", "start_ms": t + 41.0, "duration_ms": 4.8, "depth": 7, "attrs": {}},
        {"name": "response write 24.3 KB", "kind": "response", "start_ms": round(t + 47.75, 3), "duration_ms": 0.42, "depth": 1, "attrs": {"bytes": 24310}},
        {"name": "debugbar", "kind": "other", "start_ms": round(t + 48.2, 3), "duration_ms": 0.36, "depth": 1, "attrs": {"note": "collector + injection"}},
        {"name": "cache get shop:12:settings", "kind": "cache", "start_ms": round(q2["start_ms"] + 0.7, 3), "duration_ms": 0.21, "depth": 1 if flat else 7, "attrs": {"cache.hit": False, "store": "redis"}},
        {"name": "redis GET rate:user:7", "kind": "redis", "start_ms": round(q2["start_ms"] + 0.95, 3), "duration_ms": 0.34, "depth": 1 if flat else 7, "attrs": {"db.system": "redis", "db.statement": "GET rate:user:7"}},
    ]
    for i, x in enumerate(queries):
        timeline.append({"name": x["sql"], "kind": "db", "start_ms": x["start_ms"], "duration_ms": x["duration_ms"],
                         "depth": 1 if flat else (3 if i == 0 else 4 if i == 1 else 7),
                         "attrs": {"db.system": "mysql", "db.connection": x["connection"], "code.source": x["source"]}})
    timeline += [
        {"name": "GET https://api.shipping.example.com/v1/tracking", "kind": "http", "start_ms": t + 2, "duration_ms": 31.4, "depth": 1 if flat else 7,
         "attrs": {"http.method": "GET", "http.status_code": 200, "server.address": "api.shipping.example.com"}},
        {"name": "queue dispatch SyncOrderStats", "kind": "queue", "start_ms": t + 34.2, "duration_ms": 0.9, "depth": 1 if flat else 7, "attrs": {"queue": "default"}},
        {"name": "mail queued: DailyDigest", "kind": "mail", "start_ms": t + 35.4, "duration_ms": 0.5, "depth": 1 if flat else 7, "attrs": {"to": "jane@example.com"}},
    ]
    if kind == "page":  # the first request after the process started
        timeline.insert(0, {"name": "Application boot", "kind": "boot", "start_ms": 0, "duration_ms": 412.6, "depth": 0,
                            "attrs": {"before_request": "true", "providers": 23, "routes": 214}})
    boot = {"started_at": "2026-12-03T15:04:04.652Z", "ready_ms": 412.6, "uptime_s": 0.44 if kind == "page" else 7512,
            "first_request": kind == "page"}

    logs = [
        {"time": "2026-12-03T15:04:05.101Z", "level": "DEBUG", "message": "resolved shop", "attrs": {"shop_id": 12, "user_id": 7}, "source": "app/http/shop.go:24"},
        {"time": "2026-12-03T15:04:05.109Z", "level": "DEBUG", "message": "orders filter applied", "attrs": {"status": status_filter, "sort": "-placed_at", "page": 1}, "source": src + ":60"},
        {"time": "2026-12-03T15:04:05.168Z", "level": "INFO", "message": "orders listed", "attrs": {"count": 15, "total": 87}, "source": src + ":90"},
        {"time": "2026-12-03T15:04:05.190Z", "level": "WARN", "message": "tracking API slow response", "attrs": {"provider": "ups", "duration_ms": 31.4, "threshold_ms": 25}, "source": "app/shipping/tracking.go:118"},
        {"time": "2026-12-03T15:04:05.193Z", "level": "ERROR", "message": "could not refresh tracking for shipment", "attrs": {"shipment_id": 88123, "error": "tracking: 429 Too Many Requests", "retry_in": "30s"}, "source": "app/shipping/tracking.go:131"},
        {"time": "2026-12-03T15:04:05.199Z", "level": "INFO", "message": "dispatched job SyncOrderStats", "attrs": {"queue": "default", "job_id": "01JE9X3K8V2"}, "source": "app/jobs/dispatch.go:44"},
    ]

    props = orders_props(status_filter)
    rec = {
        "id": "PLACEHOLDER", "time": "2026-12-03T15:04:05.090Z", "method": "GET",
        "path": "/admin/orders?status=%s" % status_filter, "status": 200, "duration_ms": total,
        "route": {"name": "orders.index", "pattern": "GET /admin/orders", "handler": "app/http/orders.Index",
                  "middleware": ["session", "csrf", "auth", "verified", "role:admin", "inertia"]},
        "kind": kind, "queries": queries, "query_ms": query_ms, "errors": [], "logs": logs, "memory_bytes": 3481240,
        "request": {"url": "http://localhost:8000/admin/orders?status=%s" % status_filter, "headers": headers_page(inertia=kind == "inertia"),
                    "query": {"status": [status_filter]}, "form": {}, "json": None, "ip": "127.0.0.1"},
        "response": {"headers": {"Content-Type": ["text/html; charset=utf-8" if kind == "page" else "application/json"],
                                 "Cache-Control": ["no-cache, private"], "Set-Cookie": ["***"], "Vary": ["X-Inertia"],
                                 "X-Debugbar-Id": ["PLACEHOLDER"]} | ({"X-Inertia": ["true"]} if kind == "inertia" else {}),
                     "size_bytes": 24310 if kind == "page" else 18234, "redirect": ""},
        "n_plus_one": nplus, "timeline": timeline,
        "session": {"_token": "***", "_previous": {"url": "http://localhost:8000/admin"}, "auth_id": 7,
                    "locale": "en", "orders.last_filter": {"status": status_filter}, "_flash": {"old": [], "new": []}},
        "user": dict(SELLER, shop_id=12, roles=["admin"], email_verified_at="2025-03-14T10:22:00Z", created_at="2025-03-14T10:20:11Z"),
        "inertia": {"component": "Orders/Index", "url": "/admin/orders?status=%s" % status_filter, "version": "9f2c1e7a",
                    "props": props, "deferred": {"default": ["stats"], "charts": ["revenue", "top_products"]}, "partial": ""},
        "runtime": {"go_version": "go1.27.1", "goroutines": 18, "memory_bytes": 3481240, "gc_runs": 1, "app_env": "local", "laravel_version": "0.1.1"},
        "boot": boot,
    }
    return rec


def partial_record():
    rec = page_record(kind="inertia")
    rec["queries"] = [
        q("select `status`, count(*) as aggregate, sum(`total`) as revenue from `orders` where `shop_id` = ? and `placed_at` >= ? group by `status`", [12, "2026-11-01 00:00:00"], 7.9, 1.2, "app/http/orders.go:104"),
        q("select * from `sessions` where `id` = ? limit 1", ["Zk3pQ1vYw2tE8mBf0aXc"], 0.7, 0.4, "app/middleware/session.go:41"),
    ]
    rec["queries"].sort(key=lambda x: x["start_ms"])
    rec["query_ms"] = 8.6
    rec["n_plus_one"] = []
    rec["duration_ms"] = 14.2
    rec["timeline"] = [{"name": "GET /admin/orders", "kind": "request", "start_ms": 0, "duration_ms": 14.2, "depth": 0, "attrs": {}}]
    rec["logs"] = [{"time": "2026-12-03T15:04:09.010Z", "level": "DEBUG", "message": "partial reload", "attrs": {"only": ["stats"]}, "source": "inertia/partial.go:31"}]
    rec["request"]["headers"] = headers_page(inertia=True, partial="stats")
    rec["inertia"]["partial"] = "stats"
    rec["inertia"]["props"] = {"stats": {"paid": {"count": 87, "revenue": 18456.5}, "shipped": {"count": 312, "revenue": 70110.0},
                                         "refunded": {"count": 4, "revenue": -611.0}}}
    rec["inertia"]["deferred"] = {}
    return rec


def json_record():
    return {
        "id": "PLACEHOLDER", "time": "2026-12-03T15:04:12.400Z", "method": "GET", "path": "/api/notifications?unread=1",
        "status": 200, "duration_ms": 6.84, "route": {"name": "api.notifications.index", "pattern": "GET /api/notifications",
                                                      "handler": "app/handlers/api/notifications.Index", "middleware": ["api", "auth:token"]},
        "kind": "json", "query_ms": 1.9, "memory_bytes": 182344,
        "queries": [
            q("select * from `personal_access_tokens` where `token` = ? limit 1", ["***"], 0.6, 0.5, "app/middleware/token.go:20"),
            q("select * from `notifications` where `notifiable_id` = ? and `read_at` is null order by `created_at` desc limit 20", [7], 1.3, 1.4, "app/handlers/api/notifications.go:18"),
        ],
        "n_plus_one": [], "errors": [], "session": None, "user": SELLER, "inertia": None,
        "logs": [{"time": "2026-12-03T15:04:12.404Z", "level": "INFO", "message": "notifications fetched", "attrs": {"count": 3}, "source": "app/handlers/api/notifications.go:25"}],
        "timeline": [{"name": "GET /api/notifications", "kind": "request", "start_ms": 0, "duration_ms": 6.84, "depth": 0, "attrs": {}}],
        "request": {"url": "http://localhost:8000/api/notifications?unread=1", "headers": {"Accept": ["application/json"], "Authorization": ["***"]},
                    "query": {"unread": ["1"]}, "form": None, "json": None, "ip": "127.0.0.1"},
        "response": {"headers": {"Content-Type": ["application/json"]}, "size_bytes": 812, "redirect": ""},
        "runtime": {"go_version": "go1.27.1", "goroutines": 17, "memory_bytes": 182344, "gc_runs": 0, "app_env": "local", "laravel_version": "0.1.1"},
    }


def error_record():
    return {
        "id": "PLACEHOLDER", "time": "2026-12-03T15:04:20.000Z", "method": "POST", "path": "/admin/orders/1042/refund",
        "status": 500, "duration_ms": 23.7, "route": {"name": "orders.refund", "pattern": "POST /admin/orders/{order}/refund",
                                                      "handler": "app/http/orders.Refund", "middleware": ["session", "csrf", "auth", "role:admin"]},
        "kind": "other", "query_ms": 3.1, "memory_bytes": 402112,
        "queries": [
            q("select * from `orders` where `id` = ? and `shop_id` = ? limit 1", [1042, 12], 0.9, 1.1, "app/http/refund.go:31"),
            q("select * from `payments` where `order_id` = ? and `status` = ? limit 1", [1042, "captured"], 0.8, 2.3, "app/http/refund.go:38"),
            q("update `orders` set `status` = ?, `updated_at` = ? where `id` = ?", ["refund_pending", "2026-12-03 15:04:20", 1042], 1.4, 3.4, "app/http/refund.go:45"),
        ],
        "n_plus_one": [],
        "errors": [
            {"message": "payments: refund failed: gateway returned 402 (insufficient merchant balance)", "type": "*payments.GatewayError", "status": 500, "panic": False,
             "stack": ["app/payments/gateway.go:212 payments.(*Gateway).Refund", "app/http/refund.go:52 orders.Refund",
                       "go.laravel.com/routing/router.go:388 router.(*Router).dispatch", "go.laravel.com/middleware/stack.go:61 http.Chain.func1",
                       "app/middleware/role.go:29 middleware.Role.func1", "go.laravel.com/middleware/session.go:44 session.Start.func1",
                       "net/http/server.go:2220 http.HandlerFunc.ServeHTTP", "net/http/server.go:3210 http.serverHandler.ServeHTTP"]},
            {"message": "runtime error: invalid memory address or nil pointer dereference", "type": "runtime.Error", "status": 500, "panic": True,
             "stack": ["runtime/panic.go:262 runtime.panicmem", "app/notifications/refund.go:18 notifications.RefundFailed",
                       "app/http/refund.go:58 orders.Refund", "go.laravel.com/routing/router.go:388 router.(*Router).dispatch",
                       "net/http/server.go:2220 http.HandlerFunc.ServeHTTP"]},
        ],
        "logs": [
            {"time": "2026-12-03T15:04:20.012Z", "level": "INFO", "message": "refund requested", "attrs": {"order_id": 1042, "amount": 214.99}, "source": "app/http/refund.go:35"},
            {"time": "2026-12-03T15:04:20.019Z", "level": "ERROR", "message": "refund failed", "attrs": {"order_id": 1042, "gateway": "card", "code": 402, "<script>alert(1)</script>": "<b>not bold</b>"}, "source": "app/http/refund.go:53"},
        ],
        "timeline": [
            {"name": "POST /admin/orders/1042/refund", "kind": "request", "start_ms": 0, "duration_ms": 23.7, "depth": 0, "attrs": {}},
            {"name": "POST https://payments.example.com/v1/refunds", "kind": "http", "start_ms": 5.1, "duration_ms": 15.2, "depth": 1,
             "attrs": {"http.method": "POST", "http.status_code": 402}},
        ],
        "request": {"url": "http://localhost:8000/admin/orders/1042/refund", "headers": {"Content-Type": ["application/json"], "X-Requested-With": ["XMLHttpRequest"], "Cookie": ["***"]},
                    "query": {}, "form": {}, "json": {"amount": 214.99, "reason": "damaged_in_transit", "notify_customer": True, "password": "***", "items": [{"id": 70412, "qty": 1}]}, "ip": "127.0.0.1"},
        "response": {"headers": {"Content-Type": ["text/html; charset=utf-8"]}, "size_bytes": 5120, "redirect": ""},
        "session": {"_token": "***", "auth_id": 7}, "user": SELLER, "inertia": None,
        "runtime": {"go_version": "go1.27.1", "goroutines": 21, "memory_bytes": 402112, "gc_runs": 0, "app_env": "local", "laravel_version": "0.1.1"},
    }


def redirect_record():
    return {
        "id": "PLACEHOLDER", "time": "2026-12-03T15:03:58.000Z", "method": "POST", "path": "/login", "status": 302, "duration_ms": 88.2,
        "route": {"name": "login.store", "pattern": "POST /login", "handler": "app/handlers/auth.Login", "middleware": ["session", "csrf", "guest"]},
        "kind": "redirect", "query_ms": 1.4, "memory_bytes": 210000, "n_plus_one": [], "errors": [], "inertia": None,
        "queries": [q("select * from `users` where `email` = ? limit 1", ["jane@example.com"], 1.4, 2.0, "app/handlers/auth.go:40")],
        "logs": [{"time": "2026-12-03T15:03:58.080Z", "level": "INFO", "message": "user logged in", "attrs": {"user_id": 7}, "source": "app/handlers/auth.go:58"}],
        "timeline": [{"name": "POST /login", "kind": "request", "start_ms": 0, "duration_ms": 88.2, "depth": 0, "attrs": {}},
                     {"name": "bcrypt compare", "kind": "other", "start_ms": 4.0, "duration_ms": 79.5, "depth": 1, "attrs": {"cost": 12}}],
        "request": {"url": "http://localhost:8000/login", "headers": {"Content-Type": ["application/x-www-form-urlencoded"], "Cookie": ["***"]},
                    "query": {}, "form": {"email": ["jane@example.com"], "password": ["***"], "remember": ["on"], "_token": ["***"]}, "json": None, "ip": "127.0.0.1"},
        "response": {"headers": {"Location": ["/admin"], "Set-Cookie": ["***"]}, "size_bytes": 0, "redirect": "/admin"},
        "session": {"_token": "***", "auth_id": 7}, "user": SELLER,
        "runtime": {"go_version": "go1.27.1", "goroutines": 16, "memory_bytes": 210000, "gc_runs": 0, "app_env": "local", "laravel_version": "0.1.1"},
    }


def sparse_record():
    # Missing and null fields everywhere: the toolbar must not choke.
    return {"id": "PLACEHOLDER", "method": "GET", "path": "/robots.txt", "status": 404, "duration_ms": None, "route": "", "kind": "other",
            "queries": None, "request": None, "response": None, "timeline": None, "logs": None, "errors": None,
            "session": None, "user": None, "inertia": None, "runtime": None}


def main():
    os.makedirs(OUT, exist_ok=True)
    fixtures = {
        "page": page_record(),
        "inertia": page_record(kind="inertia", status_filter="shipped"),
        "partial": partial_record(),
        "json": json_record(),
        "error": error_record(),
        "redirect": redirect_record(),
        "sparse": sparse_record(),
    }
    for name, rec in fixtures.items():
        with open(os.path.join(OUT, name + ".json"), "w", encoding="utf-8") as f:
            json.dump(rec, f, ensure_ascii=False, indent=1)
        print("wrote", name)


if __name__ == "__main__":
    main()
