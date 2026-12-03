"use strict";

const crypto = require("crypto");
const fs = require("fs");
const path = require("path");
const axios = require("axios");
const chokidar = require("chokidar");
require("dotenv").config({ path: path.join(__dirname, ".env") });

const resolvePath = (raw) =>
  path.isAbsolute(raw) ? raw : path.resolve(__dirname, raw);

const WATCH_DIR = resolvePath(process.env.WATCH_DIR || "../outputs");
const ARCHIVE_DIR = resolvePath(process.env.ARCHIVE_DIR || "../archive");
const FAILED_DIR = resolvePath(process.env.FAILED_DIR || "../outputs/failed");
const STATE_FILE = resolvePath(process.env.STATE_FILE || "../state/processed.json");
const FAILED_LOG = path.join(__dirname, "failed_ingest.log");

const BACKEND_ENDPOINT =
  process.env.BACKEND_ENDPOINT || "http://127.0.0.1:8000/api/v1/ingest";
const BACKEND_API_KEY = process.env.BACKEND_API_KEY || "";
const DEBOUNCE_SECONDS = parseFloat(process.env.DEBOUNCE_SECONDS || "2.0");
const BASE_DELAY_SECONDS = parseFloat(process.env.BASE_DELAY_SECONDS || "2.0");
const MAX_DELAY_SECONDS = parseFloat(process.env.MAX_DELAY_SECONDS || "30.0");
const MAX_RETRIES = parseInt(process.env.MAX_RETRIES || "4", 10);
const ARCHIVE_AFTER_SEND =
  (process.env.ARCHIVE_AFTER_SEND || "false").toLowerCase() === "true";

const RETRYABLE_STATUSES = new Set([408, 429, 500, 502, 503, 504]);
const NON_RETRYABLE_STATUSES = new Set([400, 401, 403, 422]);
const ALLOWED_EXTS = new Set([".json", ".md"]);

function isIgnoredFile(filePath) {
  const name = path.basename(filePath);
  if (filePath.startsWith(FAILED_DIR + path.sep)) return true;
  if (
    name.startsWith(".") ||
    name.startsWith("~") ||
    name.endsWith(".tmp") ||
    name.endsWith(".swp") ||
    name.endsWith("~")
  ) {
    return true;
  }
  return !ALLOWED_EXTS.has(path.extname(name).toLowerCase());
}

function computeSha256(filePath) {
  const buf = fs.readFileSync(filePath);
  return crypto.createHash("sha256").update(buf).digest("hex");
}

function loadState() {
  if (!fs.existsSync(STATE_FILE)) return { processed: {} };
  try {
    const data = JSON.parse(fs.readFileSync(STATE_FILE, "utf8"));
    if (!data.processed) data.processed = {};
    return data;
  } catch {
    return { processed: {} };
  }
}

function saveState(state) {
  fs.mkdirSync(path.dirname(STATE_FILE), { recursive: true });
  const tmp = STATE_FILE + ".tmp";
  fs.writeFileSync(tmp, JSON.stringify(state, null, 2), "utf8");
  fs.renameSync(tmp, STATE_FILE);
}

function logFailedIngest(filename, reason) {
  const ts = new Date().toISOString();
  fs.appendFileSync(FAILED_LOG, `[${ts}] ${filename}: ${reason}\n`, "utf8");
}

function extractFrontmatter(text) {
  if (!text.startsWith("---\n") && !text.startsWith("---\r\n")) {
    return { metadata: {}, body: text };
  }
  const lines = text.split(/\r?\n/);
  const endIdx = lines.findIndex((line, i) => i > 0 && line.trim() === "---");
  if (endIdx === -1) return { metadata: {}, body: text };
  const metadata = {};
  for (let i = 1; i < endIdx; i++) {
    const idx = lines[i].indexOf(":");
    if (idx !== -1) {
      metadata[lines[i].slice(0, idx).trim()] = lines[i].slice(idx + 1).trim();
    }
  }
  const body = lines.slice(endIdx + 1).join("\n").trimStart();
  return { metadata, body };
}

function quarantineFile(filePath, reason) {
  fs.mkdirSync(FAILED_DIR, { recursive: true });
  const name = path.basename(filePath);
  fs.renameSync(filePath, path.join(FAILED_DIR, name));
  fs.writeFileSync(path.join(FAILED_DIR, `${name}.error.txt`), reason + "\n", "utf8");
  logFailedIngest(name, `quarantined (${reason})`);
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function dispatchWithRetry(payload) {
  const headers = { "Content-Type": "application/json" };
  if (BACKEND_API_KEY) {
    headers["Authorization"] = `Bearer ${BACKEND_API_KEY}`;
  }

  for (let attempt = 0; attempt <= MAX_RETRIES; attempt++) {
    let errReason = "";
    try {
      const resp = await axios.post(BACKEND_ENDPOINT, payload, {
        headers,
        timeout: 15000,
        validateStatus: () => true,
      });
      if (resp.status === 200 || resp.status === 201) {
        return { ok: true, reason: "ok" };
      }
      if (NON_RETRYABLE_STATUSES.has(resp.status)) {
        return { ok: false, reason: `non_retryable_http_${resp.status}` };
      }
      if (!RETRYABLE_STATUSES.has(resp.status)) {
        return { ok: false, reason: `unexpected_http_${resp.status}` };
      }
      errReason = `http_${resp.status}`;
    } catch (err) {
      errReason = `network_error: ${err.message}`;
    }

    if (attempt < MAX_RETRIES) {
      const delaySec = Math.min(
        BASE_DELAY_SECONDS * Math.pow(2, attempt) + Math.random(),
        MAX_DELAY_SECONDS
      );
      console.log(
        `[worker-node] Retry ${attempt + 1}/${MAX_RETRIES} for ${payload.filename} in ${delaySec.toFixed(2)}s (${errReason})`
      );
      await sleep(delaySec * 1000);
    } else {
      return { ok: false, reason: `exhausted_retries: ${errReason}` };
    }
  }
  return { ok: false, reason: "unknown_error" };
}

async function processFile(filePath) {
  if (!fs.existsSync(filePath) || isIgnoredFile(filePath)) return;

  const fileHash = computeSha256(filePath);
  const name = path.basename(filePath);
  const state = loadState();
  if (state.processed[name] && state.processed[name].sha256 === fileHash) {
    return;
  }

  const stat = fs.statSync(filePath);
  const createdAt = stat.mtime.toISOString();
  const raw = fs.readFileSync(filePath, "utf8");
  const ext = path.extname(name).toLowerCase();

  let payload;
  try {
    if (ext === ".json") {
      payload = {
        filename: name,
        sha256: fileHash,
        created_at: createdAt,
        format: "json",
        content: JSON.parse(raw),
        metadata: {},
      };
    } else {
      const { metadata, body } = extractFrontmatter(raw);
      payload = {
        filename: name,
        sha256: fileHash,
        created_at: createdAt,
        format: "markdown",
        content: body,
        metadata,
      };
    }
  } catch (err) {
    logFailedIngest(name, `validation_error: ${err.message}`);
    quarantineFile(filePath, `validation_error: ${err.message}`);
    return;
  }

  const { ok, reason } = await dispatchWithRetry(payload);
  if (ok) {
    const latest = loadState();
    latest.processed[name] = {
      sha256: fileHash,
      processed_at: new Date().toISOString(),
      worker: "node",
    };
    saveState(latest);
    console.log(`[worker-node] Synced ${name} (${fileHash.slice(0, 8)})`);
    if (ARCHIVE_AFTER_SEND) {
      fs.mkdirSync(ARCHIVE_DIR, { recursive: true });
      fs.renameSync(filePath, path.join(ARCHIVE_DIR, name));
    }
  } else if (reason.startsWith("non_retryable_")) {
    logFailedIngest(name, reason);
    console.error(`[worker-node] Skipped non-retryable ${name}: ${reason}`);
  } else {
    quarantineFile(filePath, reason);
    console.error(`[worker-node] Quarantined ${name}: ${reason}`);
  }
}

function main() {
  fs.mkdirSync(WATCH_DIR, { recursive: true });
  const watcher = chokidar.watch(WATCH_DIR, {
    ignored: (p) => p !== WATCH_DIR && isIgnoredFile(p),
    depth: 0,
    ignoreInitial: false,
    awaitWriteFinish: {
      stabilityThreshold: Math.round(DEBOUNCE_SECONDS * 1000),
      pollInterval: 250,
    },
  });

  watcher
    .on("add", (p) => processFile(p))
    .on("change", (p) => processFile(p));

  console.log(`[worker-node] Watching ${WATCH_DIR} -> ${BACKEND_ENDPOINT}`);
}

main();
