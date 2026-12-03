/**
 * @vitest-environment node
 */
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { nextBackoff } from "@/sse/backoff";
import { SseReconnectClient } from "@/sse/client";
import { EventStore } from "@/sse/event-store";
import { parseSseBlock, SseParser } from "@/sse/parse-sse";
import type { RunEvent } from "@/sse/types";
import { startFixtureProcess } from "./start-fixture";

function event(sequence: number, rest: Partial<RunEvent> = {}): RunEvent {
  return {
    run_id: "run-1",
    sequence,
    type: rest.type ?? "node_succeeded",
    node_id: rest.node_id ?? "n1",
    status: rest.status ?? "succeeded",
    ...rest,
  };
}

describe("SSE 解析与退避", () => {
  it("解析分块到达的事件并忽略心跳注释", () => {
    const parser = new SseParser();
    const first = parser.push(": ping\n\nid: 1\nevent: run_event\ndata: {\"sequence\":1");
    expect(first).toEqual([]);
    const second = parser.push("}\n\n");
    expect(second).toHaveLength(1);
    expect(second[0]).toMatchObject({ id: "1", event: "run_event", data: '{"sequence":1}' });
  });

  it("解析单独事件块", () => {
    const message = parseSseBlock("id: 3\ndata: hello\ndata: world");
    expect(message).toEqual({ id: "3", data: "hello\nworld" });
  });

  it("按指数退避并截断到上限", () => {
    expect(nextBackoff(0, { initialMs: 200, maxMs: 1000, factor: 2 })).toBe(200);
    expect(nextBackoff(1, { initialMs: 200, maxMs: 1000, factor: 2 })).toBe(400);
    expect(nextBackoff(3, { initialMs: 200, maxMs: 1000, factor: 2 })).toBe(1000);
  });
});

describe("事件状态机", () => {
  it("按序号去重并合并节点状态", () => {
    const store = new EventStore("run-1");
    expect(store.apply(event(1, { type: "run_started", status: "running", node_id: undefined }))).toEqual({
      kind: "applied",
    });
    expect(store.apply(event(2, { node_id: "source", status: "running", type: "node_started" }))).toEqual({
      kind: "applied",
    });
    expect(store.apply(event(2, { node_id: "source", status: "running", type: "node_started" }))).toEqual({
      kind: "duplicate",
    });
    expect(store.lastSequence).toBe(2);
    expect(store.runStatus).toBe("running");
  });

  it("发现缺口后通过快照补齐，最终状态一致", () => {
    const store = new EventStore("run-1");
    store.apply(event(1, { type: "run_started", status: "running", node_id: undefined }));
    store.apply(event(2, { node_id: "source", status: "succeeded" }));
    const gap = store.apply(event(4, { node_id: "sink", status: "succeeded" }));
    expect(gap).toEqual({ kind: "gap", missingFrom: 3, received: 4 });
    store.applySnapshot({
      run_id: "run-1",
      last_sequence: 4,
      run_status: "succeeded",
      events: [
        event(3, { node_id: "transform", status: "succeeded" }),
        event(4, { node_id: "sink", status: "succeeded" }),
      ],
      nodes: [],
    });
    expect(store.apply(event(4, { node_id: "sink", status: "succeeded" }))).toEqual({ kind: "duplicate" });
    expect(store.lastSequence).toBe(4);
    expect(store.snapshotFetches).toBe(1);
    expect(store.gapCount).toBe(1);
    expect(
      store.expectedEquals({
        lastSequence: 4,
        runStatus: "succeeded",
        nodes: [
          { nodeId: "sink", status: "succeeded", lastSequence: 4, error: null },
          { nodeId: "source", status: "succeeded", lastSequence: 2, error: null },
          { nodeId: "transform", status: "succeeded", lastSequence: 3, error: null },
        ],
      }),
    ).toBe(true);
  });
});

describe("夹具断线重连集成", () => {
  let fixture: Awaited<ReturnType<typeof startFixtureProcess>>;

  beforeAll(async () => {
    fixture = await startFixtureProcess();
  });

  afterAll(async () => {
    await fixture.close();
  });

  it("在断线、重连和缺口补拉后与夹具期望状态一致", async () => {
    const created = await fetch(`${fixture.url}/runs`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ scenario: "disconnect_gap" }),
    });
    expect(created.status).toBe(201);
    const body = (await created.json()) as {
      run_id: string;
      expected_final: { lastSequence: number; runStatus: string | null; nodes: { nodeId: string; status: string | null }[] };
    };

    const statuses: string[] = [];
    const client = new SseReconnectClient(body.run_id, {
      eventsUrl: `${fixture.url}/runs/${body.run_id}/events`,
      snapshotUrl: `${fixture.url}/runs/${body.run_id}/snapshot`,
      backoff: { initialMs: 50, maxMs: 200, factor: 2 },
      onStatus: (status) => statuses.push(status),
    });
    client.start();

    const started = Date.now();
    while (Date.now() - started < 8000) {
      const snapshot = client.store.snapshot();
      if (
        snapshot.lastSequence === body.expected_final.lastSequence &&
        snapshot.runStatus === body.expected_final.runStatus &&
        snapshot.reconnectCount >= 1 &&
        snapshot.snapshotFetches >= 1
      ) {
        break;
      }
      await new Promise((resolve) => setTimeout(resolve, 50));
    }

    const snapshot = client.store.snapshot();
    await client.stop();

    expect(statuses).toContain("connecting");
    expect(statuses).toContain("open");
    expect(statuses).toContain("reconnecting");
    expect(snapshot.reconnectCount).toBeGreaterThanOrEqual(1);
    expect(snapshot.gapCount).toBeGreaterThanOrEqual(1);
    expect(snapshot.snapshotFetches).toBeGreaterThanOrEqual(1);
    expect(snapshot.lastSequence).toBe(8);
    expect(snapshot.runStatus).toBe("succeeded");
    expect(snapshot.events.map((item) => item.sequence)).toEqual([1, 2, 3, 4, 5, 6, 7, 8]);
    expect(
      body.expected_final.nodes.every((node) =>
        snapshot.nodes.some((actual) => actual.nodeId === node.nodeId && actual.status === node.status),
      ),
    ).toBe(true);
  }, 10000);
});
