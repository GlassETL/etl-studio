export type ConnectionStatus =
  | "idle"
  | "connecting"
  | "open"
  | "reconnecting"
  | "closed"
  | "failed";

export type RunEvent = {
  run_id: string;
  sequence: number;
  type: string;
  node_id?: string;
  port?: string;
  status?: string | null;
  timestamp?: string;
  metrics?: Record<string, number | string | null>;
  error?: { code?: string; message?: string } | null;
};

export type NodeRunState = {
  nodeId: string;
  status: string | null;
  lastSequence: number;
  error?: { code?: string; message?: string } | null;
};

export type SnapshotPayload = {
  run_id: string;
  last_sequence: number;
  events: RunEvent[];
  nodes: NodeRunState[];
  run_status: string | null;
};

export type ApplyResult =
  | { kind: "applied" }
  | { kind: "duplicate" }
  | { kind: "gap"; missingFrom: number; received: number };

export type EventStoreSnapshot = {
  runId: string;
  lastSequence: number;
  runStatus: string | null;
  events: RunEvent[];
  nodes: NodeRunState[];
  gapCount: number;
  snapshotFetches: number;
  reconnectCount: number;
};

export type SseMessage = {
  id?: string;
  event?: string;
  data: string;
  retry?: number;
};
