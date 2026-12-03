import { describe, expect, it } from "vitest";
import { emptyConfigIssues, inputFieldsByPort, outputFields, staleFields } from "@/workflow/fields";
import type { EngineWorkflow, NodeType } from "@/workflow/types";

const catalog: NodeType[] = [
  { type: "source.csv", version: 1, outputs: [{ name: "out" }] },
  { type: "transform.filter", version: 1, inputs: [{ name: "in" }], outputs: [{ name: "out" }] },
  {
    type: "transform.join",
    version: 1,
    inputs: [
      { name: "left" },
      { name: "right" },
    ],
    outputs: [{ name: "out" }],
  },
];

function wf(): EngineWorkflow {
  return {
    version: 1,
    workflow_id: "t",
    name: "t",
    resources: {},
    execution: {},
    retention: {},
    parameters: {},
    nodes: [
      {
        id: "orders",
        type: "source.csv",
        version: 1,
        config: { path: "data/orders.csv", columns: [{ name: "sku", type: "VARCHAR" }, { name: "quantity", type: "INTEGER" }, { name: "region", type: "VARCHAR" }] },
      },
      {
        id: "costs",
        type: "source.csv",
        version: 1,
        config: { path: "data/costs.csv", columns: [{ name: "sku", type: "VARCHAR" }, { name: "region", type: "VARCHAR" }, { name: "unit_cost", type: "DECIMAL(18,4)" }] },
      },
      { id: "joined", type: "transform.join", version: 1, config: { join_type: "inner", keys: [{ left: "sku", right: "sku" }, { left: "region", right: "region" }], conflict: "suffix" } },
    ],
    edges: [
      { source: "orders", source_port: "out", target: "joined", target_port: "left" },
      { source: "costs", source_port: "out", target: "joined", target_port: "right" },
    ],
  };
}

describe("字段推断与失效", () => {
  it("复合 Join 输出包含左右字段且重名加后缀", () => {
    const out = outputFields(wf(), catalog, "joined");
    const names = out.map((f) => f.name);
    expect(names).toContain("sku");
    expect(names).toContain("quantity");
    expect(names).toContain("unit_cost");
    expect(names).toContain("sku_right");
    expect(names).toContain("region_right");
  });

  it("过滤条件引用已不存在的字段时可见", () => {
    const doc = wf();
    doc.nodes.push({
      id: "valid",
      type: "transform.filter",
      version: 1,
      config: { condition: { field: "qty", operator: "gt", value: 0 } },
    });
    doc.edges.push({ source: "orders", source_port: "out", target: "valid", target_port: "in" });
    const ports = inputFieldsByPort(doc, catalog, "valid");
    const stale = staleFields("transform.filter", doc.nodes[3].config, ports);
    expect(stale.some((s) => s.field === "qty")).toBe(true);
    expect(stale[0].message).toMatch(/不存在/);
  });

  it("空 Join / Filter / Allocation 配置不能当作可发布", () => {
    expect(emptyConfigIssues("transform.join", {})).not.toHaveLength(0);
    expect(emptyConfigIssues("transform.filter", {})).not.toHaveLength(0);
    expect(emptyConfigIssues("transform.allocation", {})).not.toHaveLength(0);
    expect(
      emptyConfigIssues("transform.join", {
        join_type: "inner",
        keys: [{ left: "sku", right: "sku" }, { left: "region", right: "region" }],
      }),
    ).toHaveLength(0);
  });
});
