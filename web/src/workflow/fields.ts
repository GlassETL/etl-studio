import type { EngineNode, EngineWorkflow, NodeType } from "./types";

export type Field = { name: string; type?: string; nullable?: boolean };

function findType(catalog: NodeType[], node: EngineNode): NodeType | undefined {
  return catalog.find((t) => t.type === node.type && t.version === node.version) ?? catalog.find((t) => t.type === node.type);
}

function incoming(wf: EngineWorkflow, nodeId: string, port: string): EngineNode | undefined {
  const edge = wf.edges.find((e) => e.target === nodeId && e.target_port === port);
  if (!edge) return undefined;
  return wf.nodes.find((n) => n.id === edge.source);
}

function columnsFromConfig(cfg: Record<string, unknown>): Field[] | undefined {
  const cols = cfg.columns;
  if (!Array.isArray(cols) || cols.length === 0) return undefined;
  const out: Field[] = [];
  for (const c of cols) {
    if (typeof c === "string") out.push({ name: c });
    else if (c && typeof c === "object" && "name" in c) {
      const rec = c as { name: string; type?: string; nullable?: boolean; alias?: string };
      out.push({ name: rec.alias || rec.name, type: rec.type, nullable: rec.nullable });
    }
  }
  return out.length ? out : undefined;
}

export function outputFields(wf: EngineWorkflow, catalog: NodeType[], nodeId: string, seen: Set<string> = new Set()): Field[] {
  if (seen.has(nodeId)) return [];
  seen.add(nodeId);
  const node = wf.nodes.find((n) => n.id === nodeId);
  if (!node) return [];
  const cfg = node.config ?? {};
  switch (node.type) {
    case "source.csv":
    case "source.parquet":
    case "source.excel":
    case "source.json":
    case "source.mysql":
    case "source.mongodb":
    case "source.s3": {
      return columnsFromConfig(cfg) ?? [];
    }
    case "transform.filter":
    case "transform.sort":
    case "transform.limit":
    case "transform.distinct": {
      const up = incoming(wf, nodeId, "in");
      return up ? outputFields(wf, catalog, up.id, seen) : [];
    }
    case "transform.select": {
      const declared = columnsFromConfig(cfg);
      if (declared) return declared;
      return [];
    }
    case "transform.rename": {
      const up = incoming(wf, nodeId, "in");
      const src = up ? outputFields(wf, catalog, up.id, seen) : [];
      const mapping = (cfg.mapping as { from?: string; to?: string }[] | undefined) ?? (cfg.renames as { from?: string; to?: string }[] | undefined);
      if (!Array.isArray(mapping)) return src;
      return src.map((f) => {
        const hit = mapping.find((m) => m.from === f.name);
        return hit?.to ? { ...f, name: hit.to } : f;
      });
    }
    case "transform.expression": {
      const up = incoming(wf, nodeId, "in");
      const keep = cfg.keep_input_columns !== false;
      const base = keep && up ? outputFields(wf, catalog, up.id, seen) : [];
      const exprs = Array.isArray(cfg.expressions) ? (cfg.expressions as { alias?: string }[]) : [];
      return [...base, ...exprs.filter((e) => e.alias).map((e) => ({ name: String(e.alias) }))];
    }
    case "transform.join": {
      const leftN = incoming(wf, nodeId, "left");
      const rightN = incoming(wf, nodeId, "right");
      const left = leftN ? outputFields(wf, catalog, leftN.id, new Set(seen)) : [];
      const right = rightN ? outputFields(wf, catalog, rightN.id, new Set(seen)) : [];
      const conflict = String(cfg.conflict ?? "suffix");
      const leftNames = new Set(left.map((f) => f.name));
      const out = [...left];
      for (const f of right) {
        if (!leftNames.has(f.name)) {
          out.push(f);
          continue;
        }
        if (conflict === "drop_right") continue;
        if (conflict === "prefix") out.push({ ...f, name: "right_" + f.name });
        else out.push({ ...f, name: f.name + "_right" });
      }
      return out;
    }
    case "transform.aggregate": {
      const groups = Array.isArray(cfg.group_by) ? (cfg.group_by as string[]) : [];
      const aggs = Array.isArray(cfg.aggregations) ? (cfg.aggregations as { alias?: string }[]) : [];
      return [...groups.map((n) => ({ name: n })), ...aggs.filter((a) => a.alias).map((a) => ({ name: String(a.alias) }))];
    }
    case "transform.allocation": {
      const up = incoming(wf, nodeId, "amounts") ?? incoming(wf, nodeId, "in");
      const base = up ? outputFields(wf, catalog, up.id, seen) : [];
      const targets = Array.isArray(cfg.target_keys) ? (cfg.target_keys as string[]) : [];
      const extra = targets.filter((n) => !base.some((f) => f.name === n)).map((name) => ({ name }));
      return [...base, ...extra];
    }
    default: {
      const typ = findType(catalog, node);
      const requiredIn = typ?.inputs?.find((p) => p.required) ?? typ?.inputs?.[0];
      const up = requiredIn ? incoming(wf, nodeId, requiredIn.name) : incoming(wf, nodeId, "in");
      if (up) return outputFields(wf, catalog, up.id, seen);
      return columnsFromConfig(cfg) ?? [];
    }
  }
}

export function inputFieldsByPort(wf: EngineWorkflow, catalog: NodeType[], nodeId: string): Record<string, Field[]> {
  const node = wf.nodes.find((n) => n.id === nodeId);
  if (!node) return {};
  const typ = findType(catalog, node);
  const ports = typ?.inputs ?? [{ name: "in" }];
  const out: Record<string, Field[]> = {};
  for (const p of ports) {
    const up = incoming(wf, nodeId, p.name);
    out[p.name] = up ? outputFields(wf, catalog, up.id) : [];
  }
  return out;
}

export type StaleField = { path: string; field: string; message: string };

export function staleFields(nodeType: string, config: Record<string, unknown>, fieldsByPort: Record<string, Field[]>): StaleField[] {
  const names = (port: string) => new Set((fieldsByPort[port] ?? []).map((f) => f.name));
  const issues: StaleField[] = [];
  const missing = (path: string, field: string, port: string) => {
    if (!field) return;
    const set = names(port);
    if (set.size === 0) return; // unknown schema, do not pretend to know
    if (!set.has(field)) {
      issues.push({ path, field, message: `字段「${field}」在当前输入中不存在，可能已被上游删除或改名` });
    }
  };
  switch (nodeType) {
    case "transform.filter":
      walkCondition(config.condition, "condition", (p, f) => missing(p, f, "in"));
      break;
    case "transform.join":
      if (Array.isArray(config.keys)) {
        (config.keys as { left?: string; right?: string }[]).forEach((k, i) => {
          missing(`keys.${i}.left`, k.left ?? "", "left");
          missing(`keys.${i}.right`, k.right ?? "", "right");
        });
      }
      break;
    case "transform.aggregate":
      if (Array.isArray(config.group_by)) (config.group_by as string[]).forEach((f, i) => missing(`group_by.${i}`, f, "in"));
      if (Array.isArray(config.aggregations)) {
        (config.aggregations as { field?: string }[]).forEach((a, i) => {
          if (a.field) missing(`aggregations.${i}.field`, a.field, "in");
        });
      }
      break;
    case "transform.allocation":
      missing("source_id_field", String(config.source_id_field ?? ""), "amounts");
      missing("amount_field", String(config.amount_field ?? ""), "amounts");
      if (Array.isArray(config.join_keys)) (config.join_keys as string[]).forEach((f, i) => missing(`join_keys.${i}`, f, "amounts"));
      if (Array.isArray(config.target_keys)) (config.target_keys as string[]).forEach((f, i) => missing(`target_keys.${i}`, f, "weights"));
      if (config.weight_field) missing("weight_field", String(config.weight_field), "weights");
      break;
    case "transform.expression":
      // field refs inside structured expressions
      if (Array.isArray(config.expressions)) {
        (config.expressions as { expression?: unknown }[]).forEach((e, i) => collectExprFields(e.expression, `expressions.${i}`, (p, f) => missing(p, f, "in")));
      }
      break;
    default:
      break;
  }
  return issues;
}

function walkCondition(cond: unknown, path: string, visit: (path: string, field: string) => void): void {
  if (!cond || typeof cond !== "object") return;
  const rec = cond as Record<string, unknown>;
  if (typeof rec.field === "string") visit(path + ".field", rec.field);
  if (Array.isArray(rec.and)) rec.and.forEach((c, i) => walkCondition(c, `${path}.and.${i}`, visit));
  if (Array.isArray(rec.or)) rec.or.forEach((c, i) => walkCondition(c, `${path}.or.${i}`, visit));
  if (rec.not) walkCondition(rec.not, path + ".not", visit);
}

function collectExprFields(expr: unknown, path: string, visit: (path: string, field: string) => void): void {
  if (!expr || typeof expr !== "object") return;
  const rec = expr as Record<string, unknown>;
  if (typeof rec.field === "string") visit(path + ".field", rec.field);
  if (Array.isArray(rec.args)) rec.args.forEach((a, i) => collectExprFields(a, `${path}.args.${i}`, visit));
}

function hasCondition(cond: unknown): boolean {
  if (!cond || typeof cond !== "object") return false;
  const rec = cond as Record<string, unknown>;
  if (typeof rec.field === "string" && rec.field && typeof rec.operator === "string" && rec.operator) return true;
  if (Array.isArray(rec.and) && rec.and.length > 0) return rec.and.every(hasCondition);
  if (Array.isArray(rec.or) && rec.or.length > 0) return rec.or.every(hasCondition);
  if (rec.not) return hasCondition(rec.not);
  return false;
}

export function emptyConfigIssues(nodeType: string, config: Record<string, unknown>): string[] {
  const issues: string[] = [];
  const missing = (ok: boolean, label: string) => {
    if (!ok) issues.push(`请完善「${label}」，空配置不能发布`);
  };
  switch (nodeType) {
    case "transform.filter":
      missing(hasCondition(config.condition), "过滤条件");
      break;
    case "transform.join": {
      missing(typeof config.join_type === "string" && String(config.join_type).length > 0, "合并方式");
      const keys = Array.isArray(config.keys) ? (config.keys as { left?: string; right?: string }[]) : [];
      missing(keys.length > 0 && keys.every((k) => Boolean(k.left) && Boolean(k.right)), "连接键");
      break;
    }
    case "transform.aggregate": {
      const aggs = Array.isArray(config.aggregations) ? (config.aggregations as { function?: string; alias?: string }[]) : [];
      missing(aggs.length > 0 && aggs.every((a) => Boolean(a.function) && Boolean(a.alias)), "汇总指标");
      break;
    }
    case "transform.allocation":
      missing(Boolean(config.source_id_field), "费用编号字段");
      missing(Boolean(config.amount_field), "金额字段");
      missing(Array.isArray(config.target_keys) && (config.target_keys as unknown[]).length > 0, "目标键字段");
      missing(Boolean(config.method), "分摊方式");
      missing(config.precision !== undefined && config.precision !== null && config.precision !== "", "精度");
      break;
    case "transform.expression":
      missing(Array.isArray(config.expressions) && (config.expressions as unknown[]).length > 0, "计算列");
      break;
    default:
      break;
  }
  return issues;
}
