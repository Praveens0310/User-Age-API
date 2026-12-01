#!/usr/bin/env python3
"""Per-endpoint latency/throughput/error breakdown from k6 raw JSON output.

Usage:
  k6 run --out json=load-tests/results/load-raw.jsonl load-tests/load.js
  python3 load-tests/per_endpoint.py load-tests/results/load-raw.jsonl

Reads the newline-delimited JSON k6 emits with `--out json` and prints, for
each `endpoint` tag value, request count, req/s, error rate and p50/p95/p99
of http_req_duration (ms). Also prints the overall numbers. Pure stdlib.
"""

import json
import sys
from collections import defaultdict


def percentile(sorted_values, pct):
    if not sorted_values:
        return None
    idx = min(len(sorted_values) - 1, max(0, int(round(pct / 100 * len(sorted_values))) - 1))
    return sorted_values[idx]


def main(path):
    durations = defaultdict(list)
    errors = defaultdict(int)
    counts = defaultdict(int)
    start = end = None

    with open(path) as f:
        for line in f:
            try:
                rec = json.loads(line)
            except json.JSONDecodeError:
                continue
            if rec.get("type") != "Point" or rec.get("metric") != "http_req_duration":
                continue
            data = rec["data"]
            tags = data.get("tags", {})
            endpoint = tags.get("endpoint", "untagged")
            ts = data["time"]
            if start is None or ts < start:
                start = ts
            if end is None or ts > end:
                end = ts
            durations[endpoint].append(data["value"])
            counts[endpoint] += 1
            if data.get("tags", {}).get("status", "").startswith(("4", "5")):
                errors[endpoint] += 1

    # Duration span in seconds, from ISO timestamps.
    from datetime import datetime

    def parse(ts):
        return datetime.fromisoformat(ts.replace("Z", "+00:00"))

    span_s = max(1.0, (parse(end) - parse(start)).total_seconds()) if start and end else 0
    total = sum(counts.values())

    print(f"{'endpoint':<28} {'reqs':>7} {'req/s':>7} {'err%':>6} {'p50 ms':>8} {'p95 ms':>8} {'p99 ms':>8} {'max ms':>8}")
    print("-" * 88)
    all_durations = []
    for endpoint in sorted(counts):
        vals = sorted(durations[endpoint])
        all_durations.extend(vals)
        err_pct = 100.0 * errors[endpoint] / counts[endpoint]
        print(
            f"{endpoint:<28} {counts[endpoint]:>7} {counts[endpoint] / span_s:>7.1f} "
            f"{err_pct:>6.2f} {percentile(vals, 50):>8.1f} {percentile(vals, 95):>8.1f} "
            f"{percentile(vals, 99):>8.1f} {vals[-1]:>8.1f}"
        )
    all_durations.sort()
    print("-" * 88)
    print(
        f"{'OVERALL':<28} {total:>7} {total / span_s:>7.1f} "
        f"{100.0 * sum(errors.values()) / total:>6.2f} {percentile(all_durations, 50):>8.1f} "
        f"{percentile(all_durations, 95):>8.1f} {percentile(all_durations, 99):>8.1f} "
        f"{all_durations[-1]:>8.1f}"
    )
    print(f"(window: {span_s:.1f}s)")


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else "load-tests/results/load-raw.jsonl")
