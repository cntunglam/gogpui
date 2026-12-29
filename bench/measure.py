#!/usr/bin/env python3
"""Measure CPU time, GPU time, frame rate, and memory of the demo programs.

Each program prints "t=<unix seconds> frames=<n> [gpu_p95_ms=<x>]" about once per
second. The first line is a warm-up. Every later line closes one counted second.
Leave the computer unlocked and idle while this runs.
"""

import argparse
import ctypes
import os
import queue
import re
import statistics
import subprocess
import sys
import threading
import time

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
RUST = os.path.join(ROOT, "bench/gpui-rust/target/release/gpui-cards")
MIN_FRAMES = 50  # per second
MAX_INTERVAL = 1.25  # seconds that one report line may cover
TIMEOUT = 5  # seconds without a report line, enough for a program to start
REPORT = re.compile(r"t=[\d.]+ frames=(\d+)(?: gpu_p95_ms=([\d.]+))?")

libproc = ctypes.CDLL("/usr/lib/libproc.dylib")


class Timebase(ctypes.Structure):
    _fields_ = [("numer", ctypes.c_uint32), ("denom", ctypes.c_uint32)]


timebase = Timebase()
ctypes.CDLL(None).mach_timebase_info(ctypes.byref(timebase))


def usage(pid):
    """Return a process's CPU seconds and physical footprint in MB."""
    info = (ctypes.c_uint64 * 64)()  # rusage_info_v4 after its 16-byte UUID
    if libproc.proc_pid_rusage(pid, 4, ctypes.byref(info)) != 0:
        raise ProcessLookupError(pid)
    user, system, footprint = info[2], info[3], info[9]
    return (user + system) * timebase.numer / timebase.denom / 1e9, footprint / 1e6


def locked():
    out = subprocess.run(["ioreg", "-n", "Root", "-d1", "-a"], capture_output=True, text=True).stdout
    return bool(re.search(r"<key>IOConsoleLocked</key>\s*<true/>", out))


def percentile95(values):
    ordered = sorted(values)
    return ordered[min(len(ordered) * 95 // 100, len(ordered) - 1)]


def lines(stream):
    """Yield a program's lines, then None when it ends or stops printing."""
    received = queue.Queue()

    def read():
        for line in stream:
            received.put(line)
        received.put(None)

    threading.Thread(target=read, daemon=True).start()
    while True:
        try:
            line = received.get(timeout=TIMEOUT)
        except queue.Empty:
            raise TimeoutError from None
        if line is None:
            return
        yield line


def run(command, seconds):
    """Run a program and return its results, or the reason they do not count."""
    if locked():
        return None, "the screen is locked"
    program = subprocess.Popen(command, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True)
    cpu, gpu, fps, memory, last, problem = [], [], [], 0, None, None
    try:
        for line in lines(program.stdout):
            report = REPORT.match(line)
            if not report:
                continue
            now, (used, memory) = time.monotonic(), usage(program.pid)
            if last:
                frames = int(report[1])
                interval = now - last[0]
                if interval > MAX_INTERVAL or frames / interval < MIN_FRAMES:
                    problem = f"only {frames} frames in {interval:.2f} s, after {len(fps)} good seconds"
                    break
                cpu.append((used - last[1]) * 1000 / frames)
                fps.append(frames / interval)
                if report[2]:
                    gpu.append(float(report[2]))
            last = (now, used)
            if len(fps) == seconds:
                break
        else:
            problem = "the program exited early"
    except TimeoutError:
        problem = f"no report for {TIMEOUT} s, after {len(fps)} good seconds"
    except ProcessLookupError:
        problem = "the program exited early"
    finally:
        program.terminate()
        program.wait()
    if locked():
        problem = "the screen was locked"
    if problem:
        return None, problem
    return {
        "cpu p95 ms": percentile95(cpu),
        "gpu p95 ms": percentile95(gpu) if gpu else None,
        "fps": statistics.mean(fps),
        "memory MB": memory,
    }, None


def show(label, result):
    cells = [f"{name} {'-' if value is None else format(value, '.2f'):>7}" for name, value in result.items()]
    print(f"{label:22}" + "   ".join(cells), flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--seconds", type=int, default=60, help="counted seconds per run")
    parser.add_argument("--rounds", type=int, default=3)
    parser.add_argument("--apps", default="cards,quads,rust" if os.path.exists(RUST) else "cards,quads", help="comma-separated folders of cmd/demo; also rust, agent-chat, agent-diff, and agent-reply")
    parser.add_argument("--bin", default="/tmp/gogpui-bench", help="folder for the built demos")
    parser.add_argument("--tags", default="", help="Go build tags for the demos")
    args = parser.parse_args()

    apps = {}
    for name in args.apps.split(","):
        if name == "rust":
            if not os.path.exists(RUST):
                sys.exit("build bench/gpui-rust first, or leave rust out of --apps")
            apps["rust gpui cards"] = [RUST]
            continue
        binary = os.path.join(args.bin, name)
        package, options = f"./cmd/demo/{name}", ["-scroll"] if name == "list" else []
        if name.startswith("agent-"):  # agent-chat, agent-diff, agent-reply
            package, options = "./cmd/agent-demo", ["-measure", name.removeprefix("agent-")]
        subprocess.run(
            ["go", "build", "-tags", args.tags, "-ldflags=-s -w", "-o", binary, package],
            cwd=ROOT, check=True, env={**os.environ, "CGO_ENABLED": "0"},
        )
        apps[f"gogpui {name}"] = [binary, "-inactive"] + options

    results = {name: [] for name in apps}
    for number in range(args.rounds):
        order = list(apps) if number % 2 == 0 else list(reversed(apps))
        for name in order:
            result, problem = run(apps[name], args.seconds)
            if problem:
                print(f"{name:22}INVALID: {problem}", flush=True)
                continue
            results[name].append(result)
            show(name, result)

    print("\nMedian of valid runs")
    for name, runs in results.items():
        if runs:
            show(f"{name} ({len(runs)})", {
                key: None if runs[0][key] is None else statistics.median(r[key] for r in runs) for key in runs[0]
            })
    if any(len(runs) < args.rounds for runs in results.values()):
        sys.exit(1)


if __name__ == "__main__":
    main()
