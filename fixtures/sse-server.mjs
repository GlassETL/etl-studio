#!/usr/bin/env node
/**
 * ETL Studio 前端技术验证用 SSE 夹具服务。
 * 这不是正式引擎或平台 API，也不代表 M7 Server 已实现。
 * 仅用于证明前端能在断线后重连，并在缺口时补拉快照，最终状态一致。
 */
import http from "node:http";
import { resolve } from "node:path";
import { pathToFileURL, URL } from "node:url";

const PORT = Number(process.env.PORT || 8787);
const HOST = process.env.HOST || "127.0.0.1";

/** @typedef {{ sequence: number, type: string, node_id?: string, status?: string, error?: { code?: string, message?: string } | null }} EventSpec */

/**
 * @param {string} runId
 * @returns {{ events: object[], expected: object }}
 */
function buildScenarioEvents(runId) {
  const specs = [
    { sequence: 1, type: "run_started", status: "running" },
    { sequence: 2, type: "node_started", node_id: "source_csv", status: "running" },
    { sequence: 3, type: "node_succeeded", node_id: "source_csv", status: "succeeded" },
    { sequence: 4, type: "node_started", node_id: "aggregate", status: "running" },
    { sequence: 5, type: "node_succeeded", node_id: "aggregate", status: "succeeded" },
    { sequence: 6, type: "node_started", node_id: "sink_parquet", status: "running" },
    { sequence: 7, type: "node_succeeded", node_id: "sink_parquet", status: "succeeded" },
    { sequence: 8, type: "run_succeeded", status: "succeeded" },
  ];
  const events = specs.map((spec) => ({
    run_id: runId,
    port: spec.node_id ? "out" : undefined,
    timestamp: new Date(Date.UTC(2026, 11, 3, 8, 0, spec.sequence)).toISOString(),
    metrics: null,
    error: spec.error ?? null,
    ...spec,
  }));
  return {
    events,
    expected: {
      lastSequence: 8,
      runStatus: "succeeded",
      nodes: [
        { nodeId: "aggregate", status: "succeeded", lastSequence: 5, error: null },
        { nodeId: "sink_parquet", status: "succeeded", lastSequence: 7, error: null },
        { nodeId: "source_csv", status: "succeeded", lastSequence: 3, error: null },
      ],
    },
  };
}

let nextId = 1;
/** @type {Map<string, any>} */
const runs = new Map();

function createRun(scenario = "disconnect_gap") {
  const runId = `fixture-run-${nextId++}`;
  const built = buildScenarioEvents(runId);
  const run = {
    id: runId,
    scenario,
    events: built.events,
    expected: built.expected,
    connections: 0,
    createdAt: new Date().toISOString(),
  };
  runs.set(runId, run);
  return run;
}

function sendJson(res, status, body) {
  const payload = JSON.stringify(body);
  res.writeHead(status, {
    "Content-Type": "application/json; charset=utf-8",
    "Access-Control-Allow-Origin": "*",
    "Access-Control-Allow-Headers": "Last-Event-ID, Content-Type, Accept",
    "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
    "Cache-Control": "no-store",
    "Content-Length": Buffer.byteLength(payload),
  });
  res.end(payload);
}

function writeEvent(res, event) {
  res.write(`id: ${event.sequence}\n`);
  res.write(`event: run_event\n`);
  res.write(`data: ${JSON.stringify(event)}\n\n`);
}

function delay(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

async function readBody(req) {
  const chunks = [];
  for await (const chunk of req) chunks.push(chunk);
  if (!chunks.length) return {};
  try {
    return JSON.parse(Buffer.concat(chunks).toString("utf8") || "{}");
  } catch {
    return {};
  }
}

function deriveNodes(events, after = 0) {
  /** @type {Map<string, any>} */
  const nodes = new Map();
  let runStatus = null;
  let lastSequence = after;
  for (const event of events) {
    if (event.sequence <= after) continue;
    lastSequence = Math.max(lastSequence, event.sequence);
    if (event.node_id) {
      nodes.set(event.node_id, {
        nodeId: event.node_id,
        status: event.status ?? null,
        lastSequence: event.sequence,
        error: event.error ?? null,
      });
    }
    if (String(event.type).startsWith("run_") && event.status) {
      runStatus = event.status;
    }
  }
  return { lastSequence, runStatus, nodes: [...nodes.values()].sort((a, b) => a.nodeId.localeCompare(b.nodeId)) };
}

/**
 * @param {number} [port]
 * @param {string} [host]
 */
export function startFixtureServer(port = PORT, host = HOST) {
  const server = http.createServer(async (req, res) => {
    const url = new URL(req.url || "/", `http://${host}:${port}`);

    if (req.method === "OPTIONS") {
      res.writeHead(204, {
        "Access-Control-Allow-Origin": "*",
        "Access-Control-Allow-Headers": "Last-Event-ID, Content-Type, Accept",
        "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
      });
      res.end();
      return;
    }

    if (req.method === "GET" && url.pathname === "/health") {
      sendJson(res, 200, { ok: true, service: "etl-studio-sse-fixture", officialApi: false });
      return;
    }

    if (req.method === "POST" && url.pathname === "/runs") {
      const body = await readBody(req);
      const run = createRun(body.scenario || "disconnect_gap");
      sendJson(res, 201, {
        run_id: run.id,
        scenario: run.scenario,
        expected_final: run.expected,
        fixture: true,
        official_api: false,
        note: "本地验证夹具，不是 ETL Engine / Studio Server API。",
      });
      return;
    }

    const eventsMatch = url.pathname.match(/^\/runs\/([^/]+)\/events$/);
    if (req.method === "GET" && eventsMatch) {
      const run = runs.get(decodeURIComponent(eventsMatch[1]));
      if (!run) {
        sendJson(res, 404, { code: "RUN_NOT_FOUND", message: "夹具运行不存在" });
        return;
      }
      run.connections += 1;
      const connection = run.connections;
      const lastEventId = Number(req.headers["last-event-id"] || url.searchParams.get("after") || 0);
      res.writeHead(200, {
        "Content-Type": "text/event-stream; charset=utf-8",
        "Cache-Control": "no-cache, no-transform",
        Connection: "keep-alive",
        "Access-Control-Allow-Origin": "*",
        "Access-Control-Allow-Headers": "Last-Event-ID, Content-Type, Accept",
        "X-Accel-Buffering": "no",
        "X-Fixture": "true",
      });
      res.write(": fixture-connected\n\n");

      const startSeq = Number.isFinite(lastEventId) ? lastEventId + 1 : 1;
      const gapSeq = run.scenario === "disconnect_gap" ? 6 : -1;
      const disconnectAfter = run.scenario === "normal" ? Infinity : 4;

      let aborted = false;
      req.on("close", () => {
        aborted = true;
      });

      try {
        if (connection === 1 && startSeq <= disconnectAfter) {
          for (const event of run.events) {
            if (aborted) return;
            if (event.sequence < startSeq) continue;
            if (event.sequence > disconnectAfter) break;
            writeEvent(res, event);
            await delay(40);
          }
          res.end();
          return;
        }

        for (const event of run.events) {
          if (aborted) return;
          if (event.sequence < startSeq) continue;
          if (connection >= 2 && event.sequence === gapSeq) {
            continue;
          }
          writeEvent(res, event);
          await delay(40);
        }

        while (!aborted) {
          res.write(`: ping ${Date.now()}\n\n`);
          await delay(2000);
        }
      } catch {
        try {
          res.end();
        } catch {
          // ignore
        }
      }
      return;
    }

    const snapshotMatch = url.pathname.match(/^\/runs\/([^/]+)\/snapshot$/);
    if (req.method === "GET" && snapshotMatch) {
      const run = runs.get(decodeURIComponent(snapshotMatch[1]));
      if (!run) {
        sendJson(res, 404, { code: "RUN_NOT_FOUND", message: "夹具运行不存在" });
        return;
      }
      const after = Number(url.searchParams.get("after") || 0);
      const events = run.events.filter((event) => event.sequence > after);
      const derived = deriveNodes(run.events, 0);
      sendJson(res, 200, {
        run_id: run.id,
        last_sequence: derived.lastSequence,
        events,
        nodes: derived.nodes,
        run_status: derived.runStatus,
        fixture: true,
      });
      return;
    }

    sendJson(res, 404, { code: "NOT_FOUND", message: "夹具路径不存在" });
  });

  return new Promise((resolve, reject) => {
    server.listen(port, host, () => {
      const address = server.address();
      const actualPort = typeof address === "object" && address ? address.port : port;
      resolve({
        server,
        host,
        port: actualPort,
        url: `http://${host}:${actualPort}`,
        close: () =>
          new Promise((closeResolve, closeReject) => {
            server.close((error) => (error ? closeReject(error) : closeResolve()));
          }),
      });
    });
    server.on("error", reject);
  });
}

const isMain = Boolean(process.argv[1]) && import.meta.url === pathToFileURL(resolve(process.argv[1])).href;

if (isMain) {
  const started = await startFixtureServer();
  console.log(
    JSON.stringify({
      message: "SSE fixture listening",
      url: started.url,
      official_api: false,
    }),
  );
}
