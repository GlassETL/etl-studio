import { describe, expect, it } from "vitest";
import { analyzeSchema, resolveRequired } from "@/schema/analyze";
import { DEMO_FILTER_AGGREGATE_SCHEMA, DEMO_UNSUPPORTED_SCHEMA } from "@/schema/demo-schemas";
import { defaultObject, validateForm } from "@/schema/validate";
import type { JsonSchema } from "@/schema/types";

describe("动态 JSON Schema 分析", () => {
  it("接受演示 schema 中的字符串、数字、布尔、枚举、对象、数组和条件必填", () => {
    const analysis = analyzeSchema(DEMO_FILTER_AGGREGATE_SCHEMA);
    expect(analysis.issues).toEqual([]);
    expect(analysis.ok).toBe(true);
    const names = (analysis.root?.children ?? []).map((field) => field.name);
    expect(names).toEqual(
      expect.arrayContaining(["name", "mode", "enabled", "limit", "threshold", "amount", "groupBy", "metrics", "condition"]),
    );
    expect(analysis.conditionals.length).toBe(3);
    expect(analysis.dependentRequired.note).toEqual(["customExpression"]);
  });

  it("对 $ref 与 oneOf 明确报错", () => {
    const analysis = analyzeSchema(DEMO_UNSUPPORTED_SCHEMA);
    expect(analysis.ok).toBe(false);
    const codes = analysis.issues.map((issue) => issue.code);
    expect(codes).toContain("unsupported_keyword");
    expect(analysis.issues.some((issue) => issue.message.includes("$ref"))).toBe(true);
    expect(analysis.issues.some((issue) => issue.message.includes("oneOf"))).toBe(true);
  });

  it("拒绝未知关键字和 type 联合", () => {
    const schema: JsonSchema = {
      type: ["string", "number"],
      uniqueItems: true,
    };
    const analysis = analyzeSchema(schema);
    expect(analysis.ok).toBe(false);
    expect(analysis.issues.map((issue) => issue.code)).toEqual(
      expect.arrayContaining(["unknown_keyword", "unsupported_union_type"]),
    );
  });
});

describe("动态表单校验", () => {
  const analysis = analyzeSchema(DEMO_FILTER_AGGREGATE_SCHEMA);

  it("在过滤模式下要求条件对象，但不强制分组", () => {
    const values = {
      ...defaultObject(analysis.root!),
      name: "demo",
      mode: "filter",
      enabled: true,
    };
    const required = resolveRequired(values, analysis.staticRequired, analysis.conditionals, analysis.dependentRequired);
    expect(required).toEqual(expect.arrayContaining(["name", "mode", "enabled", "condition"]));
    expect(required).not.toContain("groupBy");
    const issues = validateForm(analysis, values);
    expect(issues.some((issue) => issue.path === "condition" && issue.code === "required")).toBe(true);
  });

  it("在汇总模式下要求分组列和指标数组", () => {
    const values = {
      name: "agg",
      mode: "aggregate",
      enabled: true,
      groupBy: ["sku"],
      metrics: [{ field: "amount", fn: "sum", alias: "total" }],
    };
    const issues = validateForm(analysis, values);
    expect(issues).toEqual([]);
  });

  it("在填写备注时通过 dependentRequired 要求自定义表达式", () => {
    const values = {
      name: "agg",
      mode: "aggregate",
      enabled: true,
      groupBy: ["sku"],
      metrics: [{ field: "amount", fn: "sum" }],
      note: "需要表达式",
    };
    const issues = validateForm(analysis, values);
    expect(issues.some((issue) => issue.path === "customExpression" && issue.code === "required")).toBe(true);
  });

  it("金额字段只接受十进制字符串", () => {
    const values = {
      name: "agg",
      mode: "aggregate",
      enabled: true,
      groupBy: ["sku"],
      metrics: [{ field: "amount", fn: "sum" }],
      amount: "12.30",
    };
    expect(validateForm(analysis, values)).toEqual([]);
    expect(
      validateForm(analysis, { ...values, amount: "not-a-decimal" }).some((issue) => issue.code === "decimal"),
    ).toBe(true);
  });

  it("校验整数上下限与数组对象项", () => {
    const values = {
      name: "agg",
      mode: "aggregate",
      enabled: false,
      limit: 0,
      groupBy: [],
      metrics: [{ field: "", fn: "unknown" }],
    };
    const codes = validateForm(analysis, values).map((issue) => issue.code);
    expect(codes).toEqual(expect.arrayContaining(["minimum", "minItems", "required", "enum"]));
  });
});
