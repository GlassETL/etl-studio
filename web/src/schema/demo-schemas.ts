import type { JsonSchema } from "./types";

/**
 * 演示用示例 schema，风格接近过滤 / 分组汇总配置。
 * 这不是已存在的引擎节点 schema：引擎目前只完成 M0，
 * Registry 与真实 config schema 尚未交付。
 */
export const DEMO_FILTER_AGGREGATE_SCHEMA: JsonSchema = {
  $schema: "https://json-schema.org/draft/2020-12/schema",
  title: "DemoFilterAggregateConfig",
  description:
    "演示用示例 Schema，用于验证动态表单渲染。不是 ETL Engine 已注册节点的真实 schema。",
  type: "object",
  required: ["name", "mode", "enabled"],
  additionalProperties: false,
  properties: {
    name: {
      type: "string",
      title: "配置名称",
      minLength: 1,
      maxLength: 64,
    },
    mode: {
      type: "string",
      title: "处理模式",
      enum: ["filter", "aggregate", "filter_and_aggregate"],
      description: "枚举仅用于前端验证，不代表引擎已实现对应算子。",
    },
    enabled: {
      type: "boolean",
      title: "启用",
      default: true,
    },
    limit: {
      type: "integer",
      title: "预览行数上限",
      minimum: 1,
      maximum: 1000,
      default: 100,
    },
    threshold: {
      type: "number",
      title: "阈值（普通 JS Number，不用于金额）",
      exclusiveMinimum: 0,
    },
    amount: {
      type: "string",
      title: "金额（十进制字符串）",
      description: "财务精度不得使用 JS Number，必须用十进制字符串传递。",
      format: "decimal",
    },
    groupBy: {
      type: "array",
      title: "分组列",
      minItems: 1,
      items: { type: "string", title: "列名", minLength: 1 },
    },
    metrics: {
      type: "array",
      title: "汇总指标",
      minItems: 1,
      items: {
        type: "object",
        title: "指标",
        required: ["field", "fn"],
        additionalProperties: false,
        properties: {
          field: { type: "string", title: "字段", minLength: 1 },
          fn: {
            type: "string",
            title: "聚合函数",
            enum: ["sum", "count", "avg", "max", "min"],
          },
          alias: { type: "string", title: "别名" },
        },
      },
    },
    condition: {
      type: "object",
      title: "过滤条件",
      required: ["field", "operator", "value"],
      additionalProperties: false,
      properties: {
        field: { type: "string", title: "字段", minLength: 1 },
        operator: {
          type: "string",
          title: "运算符",
          enum: ["eq", "neq", "gt", "gte", "lt", "lte"],
        },
        value: { type: "string", title: "比较值" },
      },
    },
    customExpression: {
      type: "string",
      title: "自定义表达式",
      description: "仅在填写备注时必填（dependentRequired 演示）。",
    },
    note: {
      type: "string",
      title: "备注",
    },
  },
  allOf: [
    {
      if: { properties: { mode: { const: "filter" } }, required: ["mode"] },
      then: { required: ["condition"] },
    },
    {
      if: { properties: { mode: { const: "aggregate" } }, required: ["mode"] },
      then: { required: ["groupBy", "metrics"] },
    },
    {
      if: { properties: { mode: { const: "filter_and_aggregate" } }, required: ["mode"] },
      then: { required: ["condition", "groupBy", "metrics"] },
    },
  ],
  dependentRequired: {
    note: ["customExpression"],
  },
};

/** 用于验证“不支持的 Schema 特性必须明确报错”。 */
export const DEMO_UNSUPPORTED_SCHEMA: JsonSchema = {
  title: "DemoUnsupportedSchema",
  description: "故意包含 $ref / oneOf，用于验证渲染器失败路径。",
  type: "object",
  properties: {
    source: { $ref: "#/$defs/source" },
    kind: {
      oneOf: [{ type: "string" }, { type: "number" }],
    },
  },
};
