import { resolveRequired } from "./analyze";
import type { AnalyzedField, AnalyzeResult, JsonValue, SchemaIssue } from "./types";

function issue(path: string, code: string, message: string): SchemaIssue {
  return { path, code, message };
}

function isEmpty(value: unknown): boolean {
  return value === undefined || value === null || value === "";
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function validateField(field: AnalyzedField, value: unknown, required: boolean, issues: SchemaIssue[]): void {
  if (isEmpty(value)) {
    if (required) {
      issues.push(issue(field.path || field.name, "required", `字段 “${field.title}” 为必填。`));
    }
    return;
  }

  switch (field.kind) {
    case "string":
    case "enum": {
      if (typeof value !== "string" && typeof value !== "number" && typeof value !== "boolean") {
        issues.push(issue(field.path, "type", `字段 “${field.title}” 类型不正确。`));
        return;
      }
      if (field.kind === "enum") {
        const allowed = field.enumValues ?? [];
        if (!allowed.includes(value as JsonValue)) {
          issues.push(issue(field.path, "enum", `字段 “${field.title}” 不在枚举范围内。`));
        }
      }
      if (typeof value === "string") {
        const { minLength, maxLength, pattern, format } = field.schema;
        if (minLength !== undefined && value.length < minLength) {
          issues.push(issue(field.path, "minLength", `字段 “${field.title}” 长度不能小于 ${minLength}。`));
        }
        if (maxLength !== undefined && value.length > maxLength) {
          issues.push(issue(field.path, "maxLength", `字段 “${field.title}” 长度不能大于 ${maxLength}。`));
        }
        if (pattern) {
          const re = new RegExp(pattern);
          if (!re.test(value)) {
            issues.push(issue(field.path, "pattern", `字段 “${field.title}” 不匹配 pattern。`));
          }
        }
        if (format === "decimal" && !/^-?\d+(\.\d+)?$/.test(value)) {
          issues.push(issue(field.path, "decimal", `字段 “${field.title}” 必须是十进制字符串，不能使用 JS Number。`));
        }
      }
      break;
    }
    case "number":
    case "integer": {
      if (typeof value !== "number" || !Number.isFinite(value)) {
        issues.push(issue(field.path, "type", `字段 “${field.title}” 必须是有限数字。`));
        return;
      }
      if (field.kind === "integer" && !Number.isInteger(value)) {
        issues.push(issue(field.path, "type", `字段 “${field.title}” 必须是整数。`));
      }
      const { minimum, maximum, exclusiveMinimum, exclusiveMaximum } = field.schema;
      if (minimum !== undefined && value < minimum) {
        issues.push(issue(field.path, "minimum", `字段 “${field.title}” 不能小于 ${minimum}。`));
      }
      if (maximum !== undefined && value > maximum) {
        issues.push(issue(field.path, "maximum", `字段 “${field.title}” 不能大于 ${maximum}。`));
      }
      if (exclusiveMinimum !== undefined && value <= exclusiveMinimum) {
        issues.push(issue(field.path, "exclusiveMinimum", `字段 “${field.title}” 必须大于 ${exclusiveMinimum}。`));
      }
      if (exclusiveMaximum !== undefined && value >= exclusiveMaximum) {
        issues.push(issue(field.path, "exclusiveMaximum", `字段 “${field.title}” 必须小于 ${exclusiveMaximum}。`));
      }
      break;
    }
    case "boolean": {
      if (typeof value !== "boolean") {
        issues.push(issue(field.path, "type", `字段 “${field.title}” 必须是布尔值。`));
      }
      break;
    }
    case "object": {
      if (!isRecord(value)) {
        issues.push(issue(field.path, "type", `字段 “${field.title}” 必须是对象。`));
        return;
      }
      const childRequired = new Set(field.schema.required ?? []);
      for (const child of field.children ?? []) {
        validateField(child, value[child.name], childRequired.has(child.name), issues);
      }
      if (field.schema.additionalProperties === false) {
        const allowed = new Set((field.children ?? []).map((child) => child.name));
        for (const key of Object.keys(value)) {
          if (!allowed.has(key)) {
            issues.push(issue(joinPath(field.path, key), "additionalProperties", `不允许额外字段 “${key}”。`));
          }
        }
      }
      break;
    }
    case "array": {
      if (!Array.isArray(value)) {
        issues.push(issue(field.path, "type", `字段 “${field.title}” 必须是数组。`));
        return;
      }
      const { minItems, maxItems } = field.schema;
      if (minItems !== undefined && value.length < minItems) {
        issues.push(issue(field.path, "minItems", `字段 “${field.title}” 至少需要 ${minItems} 项。`));
      }
      if (maxItems !== undefined && value.length > maxItems) {
        issues.push(issue(field.path, "maxItems", `字段 “${field.title}” 最多允许 ${maxItems} 项。`));
      }
      if (field.item) {
        value.forEach((item, index) => {
          const itemField: AnalyzedField = {
            ...field.item!,
            path: `${field.path}[${index}]`,
            title: `${field.title}[${index}]`,
          };
          validateField(itemField, item, true, issues);
        });
      }
      break;
    }
  }
}

function joinPath(base: string, key: string): string {
  return base ? `${base}.${key}` : key;
}

export function validateForm(analysis: AnalyzeResult, values: Record<string, unknown>): SchemaIssue[] {
  if (!analysis.root) {
    return analysis.issues.length ? analysis.issues : [issue("", "invalid_schema", "没有可校验的 schema。")];
  }
  if (analysis.issues.length) {
    return analysis.issues;
  }
  const issues: SchemaIssue[] = [];
  const required = new Set(
    resolveRequired(values, analysis.staticRequired, analysis.conditionals, analysis.dependentRequired),
  );
  if (analysis.root.kind === "object") {
    for (const child of analysis.root.children ?? []) {
      validateField(child, values[child.name], required.has(child.name), issues);
    }
  } else {
    validateField(analysis.root, values, required.has(analysis.root.name), issues);
  }
  return issues;
}

export function emptyValueFor(field: AnalyzedField): unknown {
  if (field.schema.default !== undefined) {
    return structuredClone(field.schema.default);
  }
  switch (field.kind) {
    case "boolean":
      return false;
    case "array":
      return [];
    case "object": {
      const objectValue = defaultObject(field);
      return Object.keys(objectValue).length > 0 ? objectValue : undefined;
    }
    default:
      return undefined;
  }
}

export function defaultObject(field: AnalyzedField): Record<string, unknown> {
  const result: Record<string, unknown> = {};
  for (const child of field.children ?? []) {
    const value = emptyValueFor(child);
    if (value !== undefined) {
      result[child.name] = value;
    }
  }
  return result;
}
