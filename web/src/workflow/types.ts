export type NodePort = { name: string; required?: boolean; multiple?: boolean; title_zh?: string };

export type NodeType = {
  type: string;
  version: number;
  category?: string;
  title?: string;
  title_zh?: string;
  description_zh?: string;
  inputs?: NodePort[] | null;
  outputs?: NodePort[] | null;
  config_schema?: unknown;
  ui_hints?: { palette_group_zh?: string };
};

export type EngineNode = { id: string; type: string; version: number; config: Record<string, unknown> };
export type EngineEdge = { source: string; source_port: string; target: string; target_port: string };

export type EngineWorkflow = {
  version: number;
  workflow_id: string;
  name: string;
  resources: Record<string, unknown>;
  execution: Record<string, unknown>;
  retention: Record<string, unknown>;
  parameters: Record<string, unknown>;
  nodes: EngineNode[];
  edges: EngineEdge[];
};

export type LayoutNode = { id: string; x: number; y: number };
export type LayoutDoc = { nodes: LayoutNode[]; viewport?: { x: number; y: number; zoom: number } };

export type Draft = {
  workflow_id: string;
  revision: number;
  definition: EngineWorkflow;
  layout: LayoutDoc | null;
};
