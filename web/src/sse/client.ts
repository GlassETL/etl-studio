import { nextBackoff, type BackoffOptions } from "./backoff";
import { EventStore } from "./event-store";
import { SseParser } from "./parse-sse";
import type { ConnectionStatus, EventStoreSnapshot, RunEvent, SnapshotPayload } from "./types";

export type SseClientOptions = {
  eventsUrl: string;
  snapshotUrl: string;
  fetchImpl?: typeof fetch;
  backoff?: BackoffOptions;
  sleep?: (ms: number) => Promise<void>;
  onStatus?: (status: ConnectionStatus) => void;
  onStore?: (snapshot: EventStoreSnapshot) => void;
  onError?: (message: string) => void;
};

export class SseReconnectClient {
  readonly store: EventStore;
  private readonly options: SseClientOptions;
  private status: ConnectionStatus = "idle";
  private controller: AbortController | undefined;
  private closedByUser = false;
  private reconnectAttempt = 0;
  private loop: Promise<void> | undefined;

  constructor(runId: string, options: SseClientOptions) {
    this.store = new EventStore(runId);
    this.options = options;
  }

  get connectionStatus(): ConnectionStatus {
    return this.status;
  }

  start(): void {
    if (this.loop) return;
    this.closedByUser = false;
    this.reconnectAttempt = 0;
    this.loop = this.runLoop().finally(() => {
      this.loop = undefined;
    });
  }

  async stop(): Promise<void> {
    this.closedByUser = true;
    this.controller?.abort();
    await this.loop;
    this.setStatus("closed");
  }

  private setStatus(status: ConnectionStatus): void {
    this.status = status;
    this.options.onStatus?.(status);
    this.options.onStore?.(this.store.snapshot());
  }

  private async runLoop(): Promise<void> {
    const sleep = this.options.sleep ?? ((ms: number) => new Promise((resolve) => setTimeout(resolve, ms)));
    while (!this.closedByUser) {
      const first = this.reconnectAttempt === 0 && this.status === "idle";
      this.setStatus(first ? "connecting" : "reconnecting");
      if (!first) {
        this.store.reconnectCount += 1;
        await sleep(nextBackoff(this.reconnectAttempt - 1, this.options.backoff));
        if (this.closedByUser) break;
      }
      try {
        await this.openStream();
        this.reconnectAttempt += 1;
      } catch (error) {
        if (this.closedByUser) break;
        const message = error instanceof Error ? error.message : String(error);
        this.options.onError?.(message);
        this.reconnectAttempt += 1;
        if (this.reconnectAttempt >= 8) {
          this.setStatus("failed");
          break;
        }
      }
    }
  }

  private async openStream(): Promise<void> {
    const fetchImpl = this.options.fetchImpl ?? fetch;
    this.controller = new AbortController();
    const headers: Record<string, string> = { Accept: "text/event-stream" };
    if (this.store.lastSequence > 0) {
      headers["Last-Event-ID"] = String(this.store.lastSequence);
    }
    const response = await fetchImpl(this.options.eventsUrl, {
      method: "GET",
      headers,
      signal: this.controller.signal,
    });
    if (!response.ok || !response.body) {
      throw new Error(`SSE 连接失败：HTTP ${response.status}`);
    }
    this.setStatus("open");
    this.reconnectAttempt = 0;
    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    const parser = new SseParser();
    try {
      while (!this.closedByUser) {
        const { done, value } = await reader.read();
        if (done) break;
        const text = decoder.decode(value, { stream: true });
        const messages = parser.push(text);
        for (const message of messages) {
          await this.handleMessage(message.data, message.event);
        }
      }
    } finally {
      reader.releaseLock();
    }
  }

  private async handleMessage(data: string, eventName?: string): Promise<void> {
    if (!data || eventName === "ping") return;
    let event: RunEvent;
    try {
      event = JSON.parse(data) as RunEvent;
    } catch {
      this.options.onError?.("收到无法解析的 SSE 数据");
      return;
    }
    if (typeof event.sequence !== "number") return;
    const result = this.store.apply(event);
    if (result.kind === "gap") {
      await this.catchUp();
      const retry = this.store.apply(event);
      if (retry.kind === "gap") {
        this.options.onError?.(`补拉后仍存在缺口：缺少 ${retry.missingFrom}`);
      }
    }
    this.options.onStore?.(this.store.snapshot());
  }

  private async catchUp(): Promise<void> {
    const fetchImpl = this.options.fetchImpl ?? fetch;
    const url = new URL(this.options.snapshotUrl, "http://localhost");
    url.searchParams.set("after", String(this.store.lastSequence));
    const requestUrl = this.options.snapshotUrl.includes("://")
      ? url.toString()
      : `${this.options.snapshotUrl}${this.options.snapshotUrl.includes("?") ? "&" : "?"}after=${this.store.lastSequence}`;
    const response = await fetchImpl(requestUrl, { headers: { Accept: "application/json" } });
    if (!response.ok) {
      throw new Error(`快照补拉失败：HTTP ${response.status}`);
    }
    const payload = (await response.json()) as SnapshotPayload;
    this.store.applySnapshot(payload);
    this.options.onStore?.(this.store.snapshot());
  }
}

export function fixtureEventsUrl(runId: string, base = "/fixture-api"): string {
  return `${base}/runs/${encodeURIComponent(runId)}/events`;
}

export function fixtureSnapshotUrl(runId: string, base = "/fixture-api"): string {
  return `${base}/runs/${encodeURIComponent(runId)}/snapshot`;
}
