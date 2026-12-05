#!/usr/bin/env python3
"""Opt-in, bounded read-only Mail API probe; never prints mail or credentials."""
import concurrent.futures
import hashlib
import json
from pathlib import Path
import statistics
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def main():
    if len(sys.argv) != 2:
        raise SystemExit("Usage: python3 scripts/probe-hostinger-performance.py /private/token-file")
    path = Path(sys.argv[1]).resolve()
    root = Path(__file__).resolve().parents[1]
    if path.is_relative_to(root) or path.stat().st_mode & 0o077:
        raise SystemExit("Token file must be private (mode 600) and outside the repository")
    token = path.read_text().strip()
    if not token or len(token) > 4096 or any(c in token for c in "\r\n"):
        raise SystemExit("Invalid token file")
    lock = threading.Lock()
    next_start = [0.0]
    records = []
    base = "https://api.mail.hostinger.com/api/v1"

    def request(route, phase, raw=False):
        # One additional request/second, even with concurrent downloads. This is
        # a conservative experiment setting, not a discovered provider quota.
        with lock:
            time.sleep(max(0, next_start[0] - time.monotonic()))
            next_start[0] = time.monotonic() + 1
        started = time.monotonic()
        req = urllib.request.Request(base + route, headers={
            "Authorization": "Bearer " + token,
            "User-Agent": "RoostMail-ReadOnly-Performance/1.0",
        })
        try:
            with urllib.request.build_opener(NoRedirect()).open(req, timeout=20) as response:
                limit = 2 << 20 if raw else 4 << 20
                body = response.read(limit + 1)
                if len(body) > limit:
                    raise RuntimeError("response_size_limit")
                status = response.status
        except urllib.error.HTTPError as error:
            # Stop on errors/429; never output response bodies, URLs or headers.
            raise RuntimeError("provider_http_" + str(error.code)) from None
        except (urllib.error.URLError, TimeoutError):
            raise RuntimeError("provider_network_error") from None
        record = {"phase": phase, "status": status, "seconds": round(time.monotonic() - started, 4), "bytes": len(body)}
        with lock:
            records.append(record)
        return hashlib.sha256(body).hexdigest() if raw else json.loads(body)

    def summary(phase, started):
        rows = [r for r in records if r["phase"] == phase]
        print(json.dumps({"phase": phase, "elapsed_seconds": round(time.monotonic() - started, 4),
                          "requests": len(rows), "response_bytes": sum(r["bytes"] for r in rows),
                          "http_median_seconds": round(statistics.median(r["seconds"] for r in rows), 4)}), flush=True)

    account = request("/me", "discovery")["data"]
    boxes = account["mailboxes"]
    print(json.dumps({"phase": "discovery", "accessible_mailboxes": len(boxes)}), flush=True)
    candidates = []
    for box in boxes[:10]:
        prefix = "/mailboxes/" + urllib.parse.quote(box["resourceId"], safe="")
        folders = request(prefix + "/folders?page=1&perPage=100", "folders")["data"]
        for folder in folders:
            if folder.get("messageCount", 0):
                candidates.append((folder["messageCount"], prefix + "/folders/" + urllib.parse.quote(folder["path"], safe="") + "/messages"))
    if not candidates:
        raise RuntimeError("no_populated_folder")
    count, route = max(candidates)
    pages = min(10, (count + 9) // 10)
    started = time.monotonic()
    small = []
    for page in range(1, pages + 1):
        small.extend(request(route + f"?page={page}&perPage=10&sort=-uid", "pages_10")["data"])
    summary("pages_10", started)
    started = time.monotonic()
    large = request(route + "?page=1&perPage=100&sort=-uid", "page_100")["data"]
    summary("page_100", started)
    print(json.dumps({"phase": "pagination_comparison", "items_small": len(small), "items_large": len(large),
                      "same_uid_sequence": [m["uid"] for m in small] == [m["uid"] for m in large]}), flush=True)
    samples = [m for m in large if 0 < m.get("size", 0) <= (1 << 20)][:4]
    if not samples:
        raise RuntimeError("no_bounded_body_sample")
    results = []
    for workers in (1, 2):
        phase = "raw_workers_" + str(workers)
        started = time.monotonic()
        with concurrent.futures.ThreadPoolExecutor(max_workers=workers) as pool:
            values = list(pool.map(lambda m: request(route + "/" + str(m["uid"]) + "/source", phase, True), samples))
        results.append(values)
        summary(phase, started)
    print(json.dumps({"phase": "raw_comparison", "sample_messages": len(samples), "identical_raw_digests": results[0] == results[1],
                      "total_requests": len(records), "spacing_seconds": 1, "provider_writes": 0}), flush=True)


if __name__ == "__main__":
    try:
        main()
    except Exception as error:
        # Unexpected exceptions can include URLs/content; only reveal their type.
        detail = str(error) if isinstance(error, RuntimeError) else type(error).__name__
        print(json.dumps({"probe_failed": detail}), flush=True)
        sys.exit(1)
