import { describe, expect, it } from "vitest";
import { definitionHasNoLayout, hasCycle, validateEdge } from "@/workflow/edge-rules";
import type { EngineWorkflow, NodeType } from "@/workflow/types";

const catalog: NodeType[] = [
  { type: "source.csv", version: 1, title_zh: "CSV", outputs: [{ name: "out" }] },
  {
    type: "transform.join",
    version: 1,
    title_zh: "左右合并",
    inputs: [
      { name: "left", required: true },
      { name: "right", required: true },
    ],
    outputs: [{ name: "out" }],
  },
  { type: "sink.parquet", version: 1, title_zh: "Parquet", inputs: [{ name: "in" }] },
];

function wf(): EngineWorkflow {
  return {
    version: 1,
    workflow_id: "demo",
    name: "demo",
    resources: {},
    execution: {},
    retention: {},
    parameters: {},
    nodes: [
      { id: "orders", type: "source.csv", version: 1, config: {} },
      { id: "costs", type: "source.csv", version: 1, config: {} },
      { id: "joined", type: "transform.join", version: 1, config: {} },
      { id: "output", type: "sink.parquet", version: 1, config: {} },
    ],
    edges: [],
  };
}

describe("画布连线规则", () => {
  it("允许 Join 的 left/right 两个输入", () => {
    const doc = wf();
    const left = { source: "orders", source_port: "out", target: "joined", target_port: "left" };
    expect(validateEdge(doc, catalog, left)).toBeNull();
    doc.edges.push(left);
    const right = { source: "costs", source_port: "out", target: "joined", target_port: "right" };
    expect(validateEdge(doc, catalog, right)).toBeNull();
  });

  it("拒绝占用已连接的非多输入端口", () => {
    const doc = wf();
    doc.edges.push({ source: "orders", source_port: "out", target: "joined", target_port: "left" });
    const issue = validateEdge(doc, catalog, { source: "costs", source_port: "out", target: "joined", target_port: "left" });
    expect(issue?.code).toBe("PORT_OCCUPIED");
    expect(issue?.message).toMatch(/已连接/);
  });

  it("拒绝不存在的端口", () => {
    const doc = wf();
    const issue = validateEdge(doc, catalog, { source: "orders", source_port: "out", target: "joined", target_port: "in" });
    expect(issue?.code).toBe("INVALID_PORT");
  });

  it("拒绝循环", () => {
    const doc = wf();
    doc.edges = [
      { source: "orders", source_port: "out", target: "joined", target_port: "left" },
      { source: "joined", source_port: "out", target: "output", target_port: "in" },
    ];
    expect(hasCycle(doc.nodes.map((n) => n.id), doc.edges)).toBe(false);
    // fabricate a back edge using a wrong but cycle-capable pair after adding a fake path
    const edges = [...doc.edges, { source: "output", source_port: "out", target: "orders", target_port: "out" }];
    expect(hasCycle(["orders", "joined", "output"], edges)).toBe(true);
  });

  it("执行定义中不得携带布局字段", () => {
    expect(definitionHasNoLayout(wf())).toBe(true);
  });
});
