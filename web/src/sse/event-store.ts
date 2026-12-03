import type { ApplyResult, EventStoreSnapshot, NodeRunState, RunEvent, SnapshotPayload } from "./types";

export class EventStore {
  readonly runId: string;
  lastSequence = 0;
  runStatus: string | null = null;
  gapCount = 0;
  snapshotFetches = 0;
  reconnectCount = 0;
  private readonly events = new Map<number, RunEvent>();
  private readonly nodes = new Map<string, NodeRunState>();

  constructor(runId: string) {
    this.runId = runId;
  }

  apply(event: RunEvent): ApplyResult {
    if (event.run_id !== this.runId) {
      throw new Error(`事件 run_id 不匹配：${event.run_id} != ${this.runId}`);
    }
    if (this.events.has(event.sequence)) {
      return { kind: "duplicate" };
    }
    if (event.sequence > this.lastSequence + 1) {
      this.gapCount += 1;
      return { kind: "gap", missingFrom: this.lastSequence + 1, received: event.sequence };
    }
    this.ingest(event);
    this.flushBuffered();
    return { kind: "applied" };
  }

  applySnapshot(snapshot: SnapshotPayload): void {
    if (snapshot.run_id !== this.runId) {
      throw new Error(`快照 run_id 不匹配：${snapshot.run_id} != ${this.runId}`);
    }
    this.snapshotFetches += 1;
    for (const event of snapshot.events) {
      if (!this.events.has(event.sequence)) {
        this.ingest(event);
      }
    }
    this.flushBuffered();
    if (snapshot.run_status) {
      this.runStatus = snapshot.run_status;
    }
  }

  snapshot(): EventStoreSnapshot {
    return {
      runId: this.runId,
      lastSequence: this.lastSequence,
      runStatus: this.runStatus,
      events: [...this.events.values()].sort((a, b) => a.sequence - b.sequence),
      nodes: [...this.nodes.values()].sort((a, b) => a.nodeId.localeCompare(b.nodeId)),
      gapCount: this.gapCount,
      snapshotFetches: this.snapshotFetches,
      reconnectCount: this.reconnectCount,
    };
  }

  expectedEquals(expected: { lastSequence: number; runStatus: string | null; nodes: NodeRunState[] }): boolean {
    if (this.lastSequence !== expected.lastSequence) return false;
    if ((this.runStatus ?? null) !== (expected.runStatus ?? null)) return false;
    const actual = this.snapshot().nodes;
    if (actual.length !== expected.nodes.length) return false;
    const byId = new Map(actual.map((node) => [node.nodeId, node]));
    return expected.nodes.every((node) => {
      const got = byId.get(node.nodeId);
      return !!got && got.status === node.status && (got.error?.message ?? null) === (node.error?.message ?? null);
    });
  }

  private ingest(event: RunEvent): void {
    this.events.set(event.sequence, event);
    if (event.node_id) {
      const current = this.nodes.get(event.node_id) ?? {
        nodeId: event.node_id,
        status: null,
        lastSequence: 0,
      };
      if (event.sequence >= current.lastSequence) {
        current.status = event.status ?? current.status;
        current.lastSequence = event.sequence;
        current.error = event.error ?? current.error ?? null;
        this.nodes.set(event.node_id, current);
      }
    }
    if (event.type.startsWith("run_") && event.status) {
      this.runStatus = event.status;
    }
  }

  private flushBuffered(): void {
    while (this.events.has(this.lastSequence + 1)) {
      this.lastSequence += 1;
    }
  }
}
