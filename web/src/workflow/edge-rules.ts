import type { EngineEdge, EngineWorkflow, NodeType } from "./types";

export type EdgeIssue = { code: string; message: string };

function typeOf(wf: EngineWorkflow, id: string, catalog: NodeType[]): NodeType | undefined {
  const node = wf.nodes.find((n) => n.id === id);
  if (!node) return undefined;
  return catalog.find((t) => t.type === node.type && t.version === node.version) ?? catalog.find((t) => t.type === node.type);
}

function ports(list: NodeType["inputs"], fallback: string): { name: string; multiple?: boolean }[] {
  if (list && list.length > 0) return list;
  return [{ name: fallback }];
}

export function validateEdge(wf: EngineWorkflow, catalog: NodeType[], edge: EngineEdge, existing: EngineEdge[] = wf.edges): EdgeIssue | null {
  if (!edge.source || !edge.target || edge.source === edge.target) {
    return { code: "INVALID_EDGE", message: "不能连接到节点自身，请选择另一个节点的端口" };
  }
  const src = wf.nodes.find((n) => n.id === edge.source);
  const tgt = wf.nodes.find((n) => n.id === edge.target);
  if (!src || !tgt) {
    return { code: "INVALID_EDGE", message: "连线两端必须是画布上已有的节点" };
  }
  const srcType = typeOf(wf, edge.source, catalog);
  const tgtType = typeOf(wf, edge.target, catalog);
  const outs = ports(srcType?.outputs ?? undefined, "out");
  const ins = ports(tgtType?.inputs ?? undefined, "in");
  if (!outs.some((p) => p.name === edge.source_port)) {
    return { code: "INVALID_PORT", message: `节点「${src.id}」没有名为 ${edge.source_port} 的输出端口` };
  }
  if (!ins.some((p) => p.name === edge.target_port)) {
    return { code: "INVALID_PORT", message: `节点「${tgt.id}」没有名为 ${edge.target_port} 的输入端口` };
  }
  const targetPort = ins.find((p) => p.name === edge.target_port);
  if (!targetPort?.multiple) {
    const taken = existing.some(
      (e) => e.target === edge.target && e.target_port === edge.target_port && !(e.source === edge.source && e.source_port === edge.source_port),
    );
    if (taken) {
      return { code: "PORT_OCCUPIED", message: `输入端口「${edge.target_port}」已连接，该端口一次只能接入一条线` };
    }
  }
  const next = [...existing.filter((e) => !(e.source === edge.source && e.source_port === edge.source_port && e.target === edge.target && e.target_port === edge.target_port)), edge];
  if (hasCycle(wf.nodes.map((n) => n.id), next)) {
    return { code: "CYCLE", message: "这条连线会形成循环，工作流必须是单向的加工路径" };
  }
  return null;
}

export function hasCycle(ids: string[], edges: EngineEdge[]): boolean {
  const incoming = new Map<string, number>(ids.map((id) => [id, 0]));
  const outs = new Map<string, string[]>();
  for (const id of ids) outs.set(id, []);
  for (const e of edges) {
    incoming.set(e.target, (incoming.get(e.target) ?? 0) + 1);
    outs.get(e.source)?.push(e.target);
  }
  const q = ids.filter((id) => (incoming.get(id) ?? 0) === 0);
  let seen = 0;
  while (q.length) {
    const n = q.shift()!;
    seen += 1;
    for (const t of outs.get(n) ?? []) {
      const v = (incoming.get(t) ?? 0) - 1;
      incoming.set(t, v);
      if (v === 0) q.push(t);
    }
  }
  return seen !== ids.length;
}

export function layoutWithoutDefinition(layout: unknown): boolean {
  if (!layout || typeof layout !== "object") return true;
  const rec = layout as Record<string, unknown>;
  return !("nodes" in rec && Array.isArray((rec as { nodes?: unknown }).nodes) && (rec as { nodes: unknown[] }).nodes.some((n) => n && typeof n === "object" && "type" in (n as object) && "config" in (n as object)));
}

export function definitionHasNoLayout(def: EngineWorkflow): boolean {
  const rec = def as unknown as Record<string, unknown>;
  return rec.layout === undefined && rec.x === undefined && rec.y === undefined && rec.position === undefined;
}
