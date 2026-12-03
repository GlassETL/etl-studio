import type { EngineWorkflow, LayoutDoc } from "./types";

export function emptyWorkflow(name: string, workflowId = "draft"): EngineWorkflow {
  return {
    version: 1,
    workflow_id: workflowId,
    name,
    resources: {
      threads: 2,
      memory_limit: "2GB",
      max_temp_directory_size: "20GB",
      timeout_seconds: 1800,
    },
    execution: { mode: "debug", materialization: "auto" },
    retention: {
      success: { keep_runs: 3, keep_results: "all_completed" },
      failure: { keep_runs: 5, keep_results: "all_completed" },
      canceled: { keep_runs: 1, keep_results: "all_completed" },
      storage: { type: "local", format: "parquet", compression: "zstd" },
      preview: { enabled: true, max_rows: 100 },
      protect_pinned: true,
      protect_referenced: true,
    },
    parameters: {},
    nodes: [],
    edges: [],
  };
}

export function emptyLayout(): LayoutDoc {
  return { nodes: [] };
}

export function newNodeId(type: string, used: Set<string>): string {
  const base = type.split(".").pop() ?? "node";
  let i = 1;
  let id = `${base}_${i}`;
  while (used.has(id)) {
    i += 1;
    id = `${base}_${i}`;
  }
  return id;
}
