"""Primary File Watcher Worker (Python)."""

from __future__ import annotations

import hashlib
import json
import os
import random
import shutil
import sys
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

import requests
from dotenv import load_dotenv
from pydantic import BaseModel, Field
from watchdog.events import FileSystemEvent, FileSystemEventHandler
from watchdog.observers import Observer

BASE_DIR = Path(__file__).resolve().parent
load_dotenv(BASE_DIR / ".env")

RETRYABLE_STATUSES = {408, 429, 500, 502, 503, 504}
NON_RETRYABLE_STATUSES = {400, 401, 403, 422}
ALLOWED_EXTS = {".json", ".md"}


class IngestPayload(BaseModel):
    filename: str
    sha256: str
    created_at: str
    format: str
    content: Any
    metadata: dict[str, Any] = Field(default_factory=dict)


def resolve_path(raw: str) -> Path:
    p = Path(raw)
    return p if p.is_absolute() else (BASE_DIR / p).resolve()


WATCH_DIR = resolve_path(os.getenv("WATCH_DIR", "../outputs"))
ARCHIVE_DIR = resolve_path(os.getenv("ARCHIVE_DIR", "../archive"))
FAILED_DIR = resolve_path(os.getenv("FAILED_DIR", "../outputs/failed"))
STATE_FILE = resolve_path(os.getenv("STATE_FILE", "../state/processed.json"))
FAILED_LOG = BASE_DIR / "failed_ingest.log"

BACKEND_ENDPOINT = os.getenv("BACKEND_ENDPOINT", "http://127.0.0.1:8000/api/v1/ingest")
BACKEND_API_KEY = os.getenv("BACKEND_API_KEY", "")
DEBOUNCE_SECONDS = float(os.getenv("DEBOUNCE_SECONDS", "2.0"))
BASE_DELAY_SECONDS = float(os.getenv("BASE_DELAY_SECONDS", "2.0"))
MAX_DELAY_SECONDS = float(os.getenv("MAX_DELAY_SECONDS", "30.0"))
MAX_RETRIES = int(os.getenv("MAX_RETRIES", "4"))
ARCHIVE_AFTER_SEND = os.getenv("ARCHIVE_AFTER_SEND", "false").lower() == "true"


def is_ignored_file(path: Path) -> bool:
    name = path.name
    if not path.is_file():
        return True
    if FAILED_DIR in path.parents:
        return True
    if name.startswith((".", "~")) or name.endswith((".tmp", ".swp", "~")):
        return True
    return path.suffix.lower() not in ALLOWED_EXTS


def wait_for_stability(path: Path, debounce_sec: float) -> bool:
    """Wait until file size and mtime remain unchanged for debounce_sec."""
    last_size = -1
    last_mtime = -1.0
    stable_since = time.monotonic()

    while True:
        if not path.exists():
            return False
        stat = path.stat()
        if stat.st_size != last_size or stat.st_mtime != last_mtime:
            last_size = stat.st_size
            last_mtime = stat.st_mtime
            stable_since = time.monotonic()
        elif time.monotonic() - stable_since >= debounce_sec:
            return True
        time.sleep(0.25)


def compute_sha256(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(65536), b""):
            h.update(chunk)
    return h.hexdigest()


def load_state() -> dict[str, Any]:
    if not STATE_FILE.exists():
        return {"processed": {}}
    try:
        data = json.loads(STATE_FILE.read_text(encoding="utf-8"))
        data.setdefault("processed", {})
        return data
    except (json.JSONDecodeError, OSError):
        return {"processed": {}}


def save_state(state: dict[str, Any]) -> None:
    STATE_FILE.parent.mkdir(parents=True, exist_ok=True)
    tmp = STATE_FILE.with_suffix(".tmp")
    tmp.write_text(json.dumps(state, indent=2, ensure_ascii=False), encoding="utf-8")
    tmp.replace(STATE_FILE)


def log_failed_ingest(filename: str, reason: str) -> None:
    ts = datetime.now(timezone.utc).isoformat()
    with FAILED_LOG.open("a", encoding="utf-8") as f:
        f.write(f"[{ts}] {filename}: {reason}\n")


def extract_frontmatter(text: str) -> tuple[dict[str, Any], str]:
    if not text.startswith("---\n") and not text.startswith("---\r\n"):
        return {}, text
    lines = text.splitlines()
    end_idx = None
    for idx in range(1, len(lines)):
        if lines[idx].strip() == "---":
            end_idx = idx
            break
    if end_idx is None:
        return {}, text
    meta: dict[str, Any] = {}
    for line in lines[1:end_idx]:
        if ":" in line:
            k, v = line.split(":", 1)
            meta[k.strip()] = v.strip()
    body = "\n".join(lines[end_idx + 1 :]).lstrip()
    return meta, body


def build_payload(path: Path, file_hash: str) -> IngestPayload:
    raw = path.read_text(encoding="utf-8")
    stat = path.stat()
    created_iso = datetime.fromtimestamp(stat.st_mtime, tz=timezone.utc).isoformat()

    if path.suffix.lower() == ".json":
        parsed = json.loads(raw)
        return IngestPayload(
            filename=path.name,
            sha256=file_hash,
            created_at=created_iso,
            format="json",
            content=parsed,
        )

    meta, body = extract_frontmatter(raw)
    return IngestPayload(
        filename=path.name,
        sha256=file_hash,
        created_at=created_iso,
        format="markdown",
        content=body,
        metadata=meta,
    )


def quarantine_file(path: Path, reason: str) -> None:
    FAILED_DIR.mkdir(parents=True, exist_ok=True)
    dest = FAILED_DIR / path.name
    shutil.move(str(path), str(dest))
    (FAILED_DIR / f"{path.name}.error.txt").write_text(reason + "\n", encoding="utf-8")
    log_failed_ingest(path.name, f"quarantined ({reason})")


def dispatch_with_retry(payload: IngestPayload) -> tuple[bool, str]:
    headers = {"Content-Type": "application/json"}
    if BACKEND_API_KEY:
        headers["Authorization"] = f"Bearer {BACKEND_API_KEY}"

    data = payload.model_dump()
    for attempt in range(MAX_RETRIES + 1):
        try:
            resp = requests.post(BACKEND_ENDPOINT, json=data, headers=headers, timeout=15)
            if resp.status_code in (200, 201):
                return True, "ok"
            if resp.status_code in NON_RETRYABLE_STATUSES:
                return False, f"non_retryable_http_{resp.status_code}"
            if resp.status_code not in RETRYABLE_STATUSES:
                return False, f"unexpected_http_{resp.status_code}"
            err_reason = f"http_{resp.status_code}"
        except requests.RequestException as exc:
            err_reason = f"network_error: {exc}"

        if attempt < MAX_RETRIES:
            delay = min(BASE_DELAY_SECONDS * (2**attempt) + random.uniform(0, 1.0), MAX_DELAY_SECONDS)
            print(f"[worker-py] Retry {attempt + 1}/{MAX_RETRIES} for {payload.filename} in {delay:.2f}s ({err_reason})")
            time.sleep(delay)
        else:
            return False, f"exhausted_retries: {err_reason}"

    return False, "unknown_error"


def process_file(path: Path) -> None:
    if is_ignored_file(path):
        return
    if not wait_for_stability(path, DEBOUNCE_SECONDS):
        return
    if is_ignored_file(path):
        return

    file_hash = compute_sha256(path)
    state = load_state()
    existing = state["processed"].get(path.name)
    if existing and existing.get("sha256") == file_hash:
        return

    try:
        payload = build_payload(path, file_hash)
    except (json.JSONDecodeError, UnicodeDecodeError) as exc:
        log_failed_ingest(path.name, f"validation_error: {exc}")
        quarantine_file(path, f"validation_error: {exc}")
        return

    ok, reason = dispatch_with_retry(payload)
    if ok:
        state = load_state()
        state["processed"][path.name] = {
            "sha256": file_hash,
            "processed_at": datetime.now(timezone.utc).isoformat(),
            "worker": "python",
        }
        save_state(state)
        print(f"[worker-py] Synced {path.name} ({file_hash[:8]})")
        if ARCHIVE_AFTER_SEND:
            ARCHIVE_DIR.mkdir(parents=True, exist_ok=True)
            shutil.move(str(path), str(ARCHIVE_DIR / path.name))
    else:
        if reason.startswith("non_retryable_"):
            log_failed_ingest(path.name, reason)
            print(f"[worker-py] Skipped non-retryable {path.name}: {reason}", file=sys.stderr)
        else:
            quarantine_file(path, reason)
            print(f"[worker-py] Quarantined {path.name}: {reason}", file=sys.stderr)


class OutputHandler(FileSystemEventHandler):
    def on_created(self, event: FileSystemEvent) -> None:
        if not event.is_directory:
            process_file(Path(event.src_path))

    def on_modified(self, event: FileSystemEvent) -> None:
        if not event.is_directory:
            process_file(Path(event.src_path))


def scan_existing() -> None:
    for p in sorted(WATCH_DIR.iterdir()):
        if not is_ignored_file(p):
            process_file(p)


def main() -> int:
    WATCH_DIR.mkdir(parents=True, exist_ok=True)
    scan_existing()

    if "--once" in sys.argv:
        return 0

    observer = Observer()
    observer.schedule(OutputHandler(), str(WATCH_DIR), recursive=False)
    observer.start()
    print(f"[worker-py] Watching {WATCH_DIR} -> {BACKEND_ENDPOINT}")
    try:
        while True:
            time.sleep(1)
    except KeyboardInterrupt:
        observer.stop()
    observer.join()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
