#!/usr/bin/env node
// Zero-dependency root dev launcher for MasalaMesh.
// Starts Go backend (:8080), peer-nutrition-agent (:4174), and flagship frontend (:5173)
// with line-prefixed logs and coordinated graceful shutdown on SIGINT / SIGTERM.

import { spawn } from "node:child_process";
import { existsSync } from "node:fs";
import { createConnection } from "node:net";
import { resolve } from "node:path";

const ROOT = resolve(import.meta.dirname, "..");

const PEER_DIR = resolve(ROOT, "peer-nutrition-agent");
const PEER_VITE = resolve(PEER_DIR, "node_modules/.bin/vite");
const FRONTEND_DIR = resolve(ROOT, "frontend");
const FRONTEND_VITE = resolve(FRONTEND_DIR, "node_modules/.bin/vite");

const SERVICES = [
  {
    name: "backend",
    label: "[backend:8080]",
    port: 8080,
    color: "\x1b[33m",
    cmd: "go",
    args: ["run", "./cmd/server"],
    cwd: resolve(ROOT, "backend"),
  },
  {
    name: "peer",
    label: "[peer:4174]",
    port: 4174,
    color: "\x1b[32m",
    cmd: existsSync(PEER_VITE) ? PEER_VITE : "npm",
    args: existsSync(PEER_VITE)
      ? ["--port", "4174", "--strictPort"]
      : ["run", "dev", "--prefix", "peer-nutrition-agent"],
    cwd: existsSync(PEER_VITE) ? PEER_DIR : ROOT,
  },
  {
    name: "frontend",
    label: "[frontend:5173]",
    port: 5173,
    color: "\x1b[36m",
    cmd: existsSync(FRONTEND_VITE) ? FRONTEND_VITE : "npm",
    args: existsSync(FRONTEND_VITE)
      ? ["--port", "5173", "--strictPort"]
      : ["run", "dev", "--prefix", "frontend"],
    cwd: existsSync(FRONTEND_VITE) ? FRONTEND_DIR : ROOT,
  },
];

const RESET = "\x1b[0m";

function probeHost(host, port) {
  return new Promise((resolvePromise) => {
    let settled = false;
    const socket = createConnection({ host, port });
    const finish = (inUse) => {
      if (settled) return;
      settled = true;
      socket.destroy();
      resolvePromise(inUse);
    };

    socket.setTimeout(300);
    socket.once("connect", () => finish(true));
    socket.once("timeout", () => finish(false));
    socket.once("error", () => finish(false));
  });
}

async function isPortInUse(port) {
  const results = await Promise.all([
    probeHost("127.0.0.1", port),
    probeHost("::1", port),
  ]);
  return results.some(Boolean);
}

const portChecks = await Promise.all(
  SERVICES.map(async (svc) => ({
    svc,
    inUse: await isPortInUse(svc.port),
  }))
);
const busy = portChecks.filter((entry) => entry.inUse).map((entry) => entry.svc);
if (busy.length > 0) {
  console.error(
    [
      "Cannot start MasalaMesh — port(s) already in use:",
      ...busy.map((svc) => `  ${svc.label} (port ${svc.port})`),
      "Stop the existing processes and retry:",
      "  lsof -tiTCP:4174,5173,8080 -sTCP:LISTEN | xargs kill",
    ].join("\n")
  );
  process.exit(1);
}

console.log(
  [
    "",
    "MasalaMesh local dev stack starting:",
    "  Flagship UI:  http://localhost:5173",
    "  Peer Agent:   http://localhost:4174",
    "  Go Gateway:   http://localhost:8080/healthz",
    "Press Ctrl+C to stop all services.",
    "",
  ].join("\n")
);

const children = [];
let shuttingDown = false;

function pipePrefixed(stream, target, prefix) {
  let buffer = "";
  stream.on("data", (chunk) => {
    buffer += chunk.toString("utf8");
    const lines = buffer.split(/\r?\n/);
    buffer = lines.pop() ?? "";
    for (const line of lines) {
      if (line.length > 0) {
        target.write(`${prefix} ${line}\n`);
      }
    }
  });
  stream.on("end", () => {
    if (buffer.length > 0) {
      target.write(`${prefix} ${buffer}\n`);
    }
  });
}

function killChildren(signal) {
  for (const child of children) {
    if (child.pid) {
      try {
        process.kill(-child.pid, signal);
      } catch (err) {
        if (err && err.code !== "ESRCH") {
          try {
            child.kill(signal);
          } catch {
            // Process already exited.
          }
        }
      }
    }
  }
}

function shutdown(exitCode = 0) {
  if (shuttingDown) return;
  shuttingDown = true;
  console.log("\nStopping MasalaMesh services...");

  killChildren("SIGTERM");

  const forceTimer = setTimeout(() => {
    killChildren("SIGKILL");
    process.exit(exitCode);
  }, 3000);
  forceTimer.unref();

  let remaining = children.filter((c) => c.exitCode === null).length;
  if (remaining === 0) {
    clearTimeout(forceTimer);
    process.exit(exitCode);
    return;
  }
  for (const child of children) {
    if (child.exitCode === null) {
      child.once("exit", () => {
        remaining--;
        if (remaining <= 0) {
          clearTimeout(forceTimer);
          process.exit(exitCode);
        }
      });
    }
  }
}

for (const svc of SERVICES) {
  const prefix = `${svc.color}${svc.label}${RESET}`;
  const child = spawn(svc.cmd, svc.args, {
    cwd: svc.cwd,
    stdio: ["ignore", "pipe", "pipe"],
    detached: true,
    env: process.env,
  });

  pipePrefixed(child.stdout, process.stdout, prefix);
  pipePrefixed(child.stderr, process.stderr, prefix);

  child.on("error", (err) => {
    console.error(`${prefix} failed to start: ${err.message}`);
    shutdown(1);
  });

  child.on("exit", (code, signal) => {
    if (!shuttingDown) {
      console.error(
        `${prefix} exited unexpectedly (${signal ?? `code ${code}`}). Shutting down stack.`
      );
      shutdown(code && code !== 0 ? code : 1);
    }
  });

  children.push(child);
}

process.on("SIGINT", () => {
  if (shuttingDown) {
    console.log("Force stopping remaining MasalaMesh services...");
    killChildren("SIGKILL");
    process.exit(130);
    return;
  }
  shutdown(0);
});
process.on("SIGTERM", () => shutdown(0));
process.on("SIGHUP", () => shutdown(0));
process.on("exit", () => killChildren("SIGTERM"));
