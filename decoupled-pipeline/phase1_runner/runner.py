"""Phase 1 Runner: Off-Peak Scheduler + Strict Rate Limiting + Jitter Sequential Executor."""

from __future__ import annotations

import json
import os
import random
import shutil
import subprocess
import sys
import time
from datetime import datetime, timedelta, timezone, tzinfo
from pathlib import Path
from typing import Any
from zoneinfo import ZoneInfo, ZoneInfoNotFoundError

try:
    from dotenv import load_dotenv
except ImportError:  # pragma: no cover
    def load_dotenv(*_args: Any, **_kwargs: Any) -> bool:
        return False


ROOT_DIR = Path(__file__).resolve().parent.parent
QUEUE_DIR = Path(__file__).resolve().parent / "queue"
PROMPTS_DIR = Path(__file__).resolve().parent / "prompts"
LOCK_FILE = Path(__file__).resolve().parent / ".runner.lock"

LIMIT_KEYWORDS = (
    "rate limit",
    "usage limit",
    "session limit",
    "too many requests",
    "quota exceeded",
    "429",
)


def env_int(name: str, default: int) -> int:
    try:
        return int(os.getenv(name, str(default)))
    except ValueError:
        return default


def get_timezone(tz_name: str) -> tzinfo:
    """Resolve IANA timezone, falling back gracefully on Windows without tzdata."""
    try:
        return ZoneInfo(tz_name)
    except ZoneInfoNotFoundError:
        if tz_name == "Asia/Seoul":
            return timezone(timedelta(hours=9), name="Asia/Seoul")
        local_tz = datetime.now().astimezone().tzinfo
        return local_tz if local_tz is not None else timezone.utc


def parse_active_windows(spec: str) -> list[tuple[int, int]]:
    """Parse comma-separated HH:MM-HH:MM windows into (start_min, end_min) tuples."""
    windows: list[tuple[int, int]] = []
    for part in spec.split(","):
        part = part.strip()
        if not part or "-" not in part:
            continue
        start_s, end_s = [x.strip() for x in part.split("-", 1)]
        sh, sm = [int(x) for x in start_s.split(":", 1)]
        eh, em = [int(x) for x in end_s.split(":", 1)]
        windows.append((sh * 60 + sm, eh * 60 + em))
    return windows


def is_in_active_window(
    now: datetime,
    windows: list[tuple[int, int]],
    start_jitter_minutes: int = 0,
) -> bool:
    """Return True if now falls inside any active window (supports midnight-crossing ranges)."""
    if not windows:
        return True
    cur_min = now.hour * 60 + now.minute
    for start_m, end_m in windows:
        adj_start = (start_m + start_jitter_minutes) % 1440
        if start_m <= end_m:
            # Normal same-day window; if jitter pushed past end_m, window is closed
            effective_start = start_m + start_jitter_minutes
            if effective_start <= cur_min < end_m:
                return True
        else:
            # Midnight-crossing window (e.g., 23:00-06:00)
            if cur_min >= adj_start or cur_min < end_m:
                return True
    return False


def is_user_recently_active(idle_minutes: int) -> bool:
    """Best-effort check for recent interactive Claude CLI activity."""
    if idle_minutes <= 0:
        return False
    cutoff = time.time() - idle_minutes * 60
    claude_dir = Path.home() / ".claude"
    if claude_dir.exists():
        for candidate in (claude_dir / "history.jsonl", claude_dir / "projects"):
            if candidate.exists():
                try:
                    if candidate.stat().st_mtime >= cutoff:
                        return True
                except OSError:
                    pass
    return False


def acquire_lock(lock_path: Path) -> bool:
    """Acquire a single-concurrency PID lock file."""
    if lock_path.exists():
        try:
            pid = int(lock_path.read_text(encoding="utf-8").strip())
            os.kill(pid, 0)
            return False
        except (ValueError, OSError):
            # Stale lock
            lock_path.unlink(missing_ok=True)
    lock_path.write_text(str(os.getpid()), encoding="utf-8")
    return True


def release_lock(lock_path: Path) -> None:
    lock_path.unlink(missing_ok=True)


def load_rate_state(path: Path) -> dict[str, Any]:
    if not path.exists():
        return {"call_timestamps": [], "cooldown_until": None, "last_call_finished_at": None}
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
        data.setdefault("call_timestamps", [])
        data.setdefault("cooldown_until", None)
        data.setdefault("last_call_finished_at", None)
        return data
    except (json.JSONDecodeError, OSError):
        return {"call_timestamps": [], "cooldown_until": None, "last_call_finished_at": None}


def save_rate_state(path: Path, state: dict[str, Any]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(".tmp")
    tmp.write_text(json.dumps(state, indent=2), encoding="utf-8")
    tmp.replace(path)


def prune_hourly_timestamps(timestamps: list[float], now_ts: float) -> list[float]:
    cutoff = now_ts - 3600.0
    return [ts for ts in timestamps if ts >= cutoff]


def detect_rate_limit(stdout: str, stderr: str) -> bool:
    combined = f"{stdout}\n{stderr}".lower()
    return any(kw in combined for kw in LIMIT_KEYWORDS)


def resolve_path(raw: str, base: Path) -> Path:
    p = Path(raw)
    return p if p.is_absolute() else (base / p).resolve()


def run_task(task_file: Path, output_dir: Path) -> tuple[bool, bool]:
    """Execute a single .task.json file. Returns (success, rate_limited)."""
    task = json.loads(task_file.read_text(encoding="utf-8"))
    cmd: list[str] = list(task.get("command", []))
    if not cmd:
        raise ValueError(f"Task {task_file.name} missing 'command'")

    prompt = task.get("prompt", "")
    if not prompt and task.get("prompt_file"):
        prompt_path = resolve_path(task["prompt_file"], task_file.parent)
        prompt = prompt_path.read_text(encoding="utf-8")
    if prompt:
        cmd.append(prompt)

    timeout = int(task.get("timeout_seconds", 300))
    proc = subprocess.run(
        cmd,
        capture_output=True,
        text=True,
        encoding="utf-8",
        timeout=timeout,
        check=False,
    )

    if detect_rate_limit(proc.stdout, proc.stderr):
        return False, True

    if proc.returncode != 0 or not proc.stdout.strip():
        print(
            f"[runner] Task {task_file.name} failed (code={proc.returncode}): {proc.stderr[:300]}",
            file=sys.stderr,
        )
        return False, False

    output_dir.mkdir(parents=True, exist_ok=True)
    out_name = task.get("output_filename") or f"{task_file.stem}.json"
    out_path = output_dir / out_name
    tmp_path = out_path.with_suffix(out_path.suffix + ".tmp")
    tmp_path.write_text(proc.stdout.strip() + "\n", encoding="utf-8")
    tmp_path.replace(out_path)
    return True, False


def main() -> int:
    load_dotenv(ROOT_DIR / ".env")
    if not acquire_lock(LOCK_FILE):
        print("[runner] Another phase1_runner instance is already running. Exiting.", file=sys.stderr)
        return 1

    try:
        tz = get_timezone(os.getenv("TIMEZONE", "Asia/Seoul"))
        windows = parse_active_windows(os.getenv("ACTIVE_HOURS", "01:00-07:00,12:00-13:30"))
        start_jitter_max = env_int("START_JITTER_MINUTES", 15)
        user_idle_min = env_int("USER_IDLE_MINUTES", 30)

        min_interval = env_int("MIN_INTERVAL_SECONDS", 120)
        jitter_max = env_int("JITTER_MAX_SECONDS", 60)
        max_per_hour = env_int("MAX_CALLS_PER_HOUR", 12)
        cooldown_min = env_int("COOLDOWN_MINUTES", 60)

        output_dir = resolve_path(os.getenv("WATCH_DIR", "./outputs"), ROOT_DIR)
        rate_state_file = resolve_path(os.getenv("RATE_STATE_FILE", "./state/rate_state.json"), ROOT_DIR)
        done_dir = QUEUE_DIR / "done"
        done_dir.mkdir(parents=True, exist_ok=True)

        session_start_jitter = random.randint(0, max(0, start_jitter_max))
        once_mode = "--once" in sys.argv
        bypass_window = "--ignore-window" in sys.argv

        print(f"[runner] Started (tz={tz}, start_jitter={session_start_jitter}m)")

        while True:
            now = datetime.now(tz)
            now_ts = time.time()
            state = load_rate_state(rate_state_file)

            # Check session cooldown
            if state.get("cooldown_until") and now_ts < float(state["cooldown_until"]):
                remaining = int(float(state["cooldown_until"]) - now_ts)
                print(f"[runner] In session cooldown ({remaining}s remaining).")
                if once_mode:
                    return 0
                time.sleep(min(60, remaining))
                continue

            # Check Off-Peak Active Window
            if not bypass_window and not is_in_active_window(now, windows, session_start_jitter):
                if once_mode:
                    print("[runner] Outside active window. Exiting (--once).")
                    return 0
                time.sleep(60)
                continue

            # Yield if user was recently active
            if not bypass_window and is_user_recently_active(user_idle_min):
                print("[runner] Recent interactive CLI activity detected. Yielding.")
                if once_mode:
                    return 0
                time.sleep(120)
                continue

            # Sliding window hourly cap
            state["call_timestamps"] = prune_hourly_timestamps(state["call_timestamps"], now_ts)
            if len(state["call_timestamps"]) >= max_per_hour:
                oldest = min(state["call_timestamps"])
                wait_sec = max(10, int(3600 - (now_ts - oldest)))
                print(f"[runner] Hourly cap ({max_per_hour}) reached. Waiting {wait_sec}s.")
                save_rate_state(rate_state_file, state)
                if once_mode:
                    return 0
                time.sleep(min(wait_sec, 60))
                continue

            # Enforce Min Interval + Random Jitter
            last_done = state.get("last_call_finished_at")
            if last_done:
                required_gap = min_interval + random.uniform(0, max(0, jitter_max))
                elapsed = now_ts - float(last_done)
                if elapsed < required_gap:
                    sleep_for = required_gap - elapsed
                    print(f"[runner] Waiting {sleep_for:.1f}s for rate interval + jitter.")
                    time.sleep(sleep_for)

            tasks = sorted(QUEUE_DIR.glob("*.task.json"))
            if not tasks:
                if once_mode:
                    return 0
                time.sleep(15)
                continue

            task_file = tasks[0]
            print(f"[runner] Executing task: {task_file.name}")
            ok, rate_limited = run_task(task_file, output_dir)
            finish_ts = time.time()

            state["call_timestamps"] = prune_hourly_timestamps(state["call_timestamps"], finish_ts)
            state["call_timestamps"].append(finish_ts)
            state["last_call_finished_at"] = finish_ts

            if rate_limited:
                state["cooldown_until"] = finish_ts + cooldown_min * 60
                print(f"[runner] Session limit detected! Entering {cooldown_min}m cooldown.")
            elif ok:
                shutil.move(str(task_file), str(done_dir / task_file.name))
                print(f"[runner] Completed task: {task_file.name}")

            save_rate_state(rate_state_file, state)
            if once_mode:
                return 0 if ok else 1
    finally:
        release_lock(LOCK_FILE)


if __name__ == "__main__":
    raise SystemExit(main())
