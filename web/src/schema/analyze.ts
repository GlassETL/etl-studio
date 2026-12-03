import type {
  AnalyzedField,
  AnalyzeResult,
  ConditionalRule,
  FieldKind,
  JsonSchema,
  SchemaIssue,
} from "./types";

const ALLOWED_KEYS = new Set([
  "$schema",
  "$id",
  "$comment",
  "title",
  "description",
  "type",
  "enum",
  "const",
  "properties",
  "required",
  "items",
  "minItems",
  "maxItems",
  "minimum",
  "maximum",
  "exclusiveMinimum",
  "exclusiveMaximum",
  "minLength",
  "maxLength",
  "pattern",
  "default",
  "format",
  "examples",
  "if",
  "then",
  "else",
  "dependentRequired",
  "allOf",
  "additionalProperties",
]);

const UNSUPPORTED_KEYS = new Set([
  "$ref",
  "$dynamicRef",
  "$recursiveRef",
  "oneOf",
  "anyOf",
  "not",
  "patternProperties",
  "prefixItems",
  "unevaluatedProperties",
  "unevaluatedItems",
  "contains",
  "propertyNames",
  "dependentSchemas",
  "ifThenElse",
  "contentMediaType",
  "contentEncoding",
  "contentSchema",
]);

function issue(path: string, code: string, message: string): SchemaIssue {
  return { path, code, message };
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function checkKeywords(schema: JsonSchema, path: string, issues: SchemaIssue[]): void {
  for (const key of Object.keys(schema)) {
    if (UNSUPPORTED_KEYS.has(key)) {
      issues.push(
        issue(
          path,
          "unsupported_keyword",
          `不支持的 JSON Schema 特性 “${key}”。通用渲染器仅支持字符串、数字、布尔、枚举、对象、数组以及有限的条件必填。`,
        ),
      );
    } else if (!ALLOWED_KEYS.has(key)) {
      issues.push(
        issue(path, "unknown_keyword", `未识别的 JSON Schema 关键字 “${key}”，已按不支持处理。`),
      );
    }
  }
  if (schema.additionalProperties !== undefined && typeof schema.additionalProperties !== "boolean") {
    issues.push(
      issue(
        path,
        "unsupported_keyword",
        "仅支持 boolean 形式的 additionalProperties；对象形式的 additionalProperties 未实现。",
      ),
    );
  }
  if (schema.items !== undefined && (Array.isArray(schema.items) || !isRecord(schema.items))) {
    issues.push(issue(path, "unsupported_items", "数组 items 仅支持单一对象 schema，不支持 tuple / prefixItems。"));
  }
}

function normalizeType(schema: JsonSchema, path: string, issues: SchemaIssue[]): FieldKind | undefined {
  if (schema.enum) {
    return "enum";
  }
  const raw = schema.type;
  if (raw === undefined) {
    if (schema.properties) return "object";
    if (schema.items) return "array";
    issues.push(issue(path, "missing_type", "缺少 type，且无法从 properties/items/enum 推断。"));
    return undefined;
  }
  if (Array.isArray(raw)) {
    issues.push(issue(path, "unsupported_union_type", "不支持 type 数组联合类型。"));
    return undefined;
  }
  if (
    raw === "string" ||
    raw === "number" ||
    raw === "integer" ||
    raw === "boolean" ||
    raw === "object" ||
    raw === "array"
  ) {
    return raw;
  }
  issues.push(issue(path, "unsupported_type", `不支持的类型 “${raw}”。`));
  return undefined;
}

function parseSimpleIfThen(schema: JsonSchema, path: string, issues: SchemaIssue[]): ConditionalRule | undefined {
  if (!schema.if && !schema.then && !schema.else) {
    return undefined;
  }
  if (!schema.if || !schema.then) {
    issues.push(issue(path, "invalid_conditional", "条件必填需要同时提供 if 与 then。"));
    return undefined;
  }
  const iff = schema.if;
  const thenSchema = schema.then;
  const elseSchema = schema.else;
  const props = iff.properties ?? {};
  const keys = Object.keys(props);
  if (keys.length !== 1 || props[keys[0]]?.const === undefined) {
    issues.push(
      issue(
        path,
        "unsupported_conditional",
        "仅支持形如 if.properties.<field>.const 的简单条件必填，更复杂的 if/then 未实现。",
      ),
    );
    return undefined;
  }
  const field = keys[0];
  if (thenSchema.properties || thenSchema.allOf || thenSchema.if) {
    issues.push(issue(path, "unsupported_conditional", "then 仅支持 required 列表，不支持嵌套 schema 合并。"));
    return undefined;
  }
  if (elseSchema && (elseSchema.properties || elseSchema.allOf || elseSchema.if)) {
    issues.push(issue(path, "unsupported_conditional", "else 仅支持 required 列表，不支持嵌套 schema 合并。"));
    return undefined;
  }
  return {
    when: { field, value: props[field]!.const as NonNullable<JsonSchema["const"]> },
    thenRequired: thenSchema.required ?? [],
    elseRequired: elseSchema?.required ?? [],
  };
}

function collectAllOf(schema: JsonSchema, path: string, issues: SchemaIssue[]): {
  merged: JsonSchema;
  conditionals: ConditionalRule[];
} {
  if (!schema.allOf) {
    const rule = parseSimpleIfThen(schema, path, issues);
    return { merged: schema, conditionals: rule ? [rule] : [] };
  }
  const merged: JsonSchema = { ...schema };
  delete merged.allOf;
  const conditionals: ConditionalRule[] = [];
  const rootRule = parseSimpleIfThen(merged, path, issues);
  if (rootRule) conditionals.push(rootRule);
  delete merged.if;
  delete merged.then;
  delete merged.else;

  schema.allOf.forEach((part, index) => {
    const partPath = `${path}/allOf/${index}`;
    checkKeywords(part, partPath, issues);
    if (part.allOf) {
      issues.push(issue(partPath, "unsupported_nested_allOf", "不支持嵌套 allOf。"));
      return;
    }
    if (part.if || part.then || part.else) {
      const rule = parseSimpleIfThen(part, partPath, issues);
      if (rule) conditionals.push(rule);
      return;
    }
    if (part.properties) {
      merged.properties = { ...(merged.properties ?? {}), ...part.properties };
    }
    if (part.required) {
      merged.required = [...new Set([...(merged.required ?? []), ...part.required])];
    }
    if (part.type && merged.type && part.type !== merged.type) {
      issues.push(issue(partPath, "allOf_type_conflict", "allOf 中的 type 与根类型冲突。"));
    }
    if (part.type && !merged.type) {
      merged.type = part.type;
    }
    if (part.dependentRequired) {
      merged.dependentRequired = { ...(merged.dependentRequired ?? {}), ...part.dependentRequired };
    }
  });
  return { merged, conditionals };
}

function analyzeField(schema: JsonSchema, path: string, name: string, issues: SchemaIssue[]): AnalyzedField | undefined {
  checkKeywords(schema, path, issues);
  const kind = normalizeType(schema, path, issues);
  if (!kind) return undefined;

  const field: AnalyzedField = {
    path,
    name,
    title: schema.title ?? name,
    description: schema.description,
    kind,
    schema,
  };

  if (kind === "enum") {
    field.enumValues = schema.enum;
  }

  if (kind === "object") {
    field.children = [];
    const properties = schema.properties ?? {};
    for (const [key, child] of Object.entries(properties)) {
      const childField = analyzeField(child, path ? `${path}.${key}` : key, key, issues);
      if (childField) field.children.push(childField);
    }
  }

  if (kind === "array") {
    if (!schema.items) {
      issues.push(issue(path, "missing_items", "数组类型必须提供 items。"));
    } else {
      const item = analyzeField(schema.items, `${path}[]`, `${name}Item`, issues);
      if (item) field.item = item;
    }
  }

  return field;
}

export function analyzeSchema(schema: JsonSchema): AnalyzeResult {
  const issues: SchemaIssue[] = [];
  if (!isRecord(schema)) {
    return { ok: false, issues: [issue("", "invalid_schema", "根 schema 必须是对象。")], staticRequired: [], conditionals: [], dependentRequired: {} };
  }

  const { merged, conditionals } = collectAllOf(schema, "", issues);
  const root = analyzeField(merged, "", merged.title ?? "root", issues);
  const ok = issues.length === 0 && !!root;
  return {
    ok,
    issues,
    title: merged.title,
    description: merged.description,
    root: ok ? root : root,
    staticRequired: merged.required ?? [],
    conditionals,
    dependentRequired: merged.dependentRequired ?? {},
  };
}

export function resolveRequired(
  values: Record<string, unknown>,
  staticRequired: string[],
  conditionals: ConditionalRule[],
  dependentRequired: Record<string, string[]>,
): string[] {
  const required = new Set(staticRequired);
  for (const rule of conditionals) {
    if (values[rule.when.field] === rule.when.value) {
      rule.thenRequired.forEach((name) => required.add(name));
    } else {
      rule.elseRequired.forEach((name) => required.add(name));
    }
  }
  for (const [field, deps] of Object.entries(dependentRequired)) {
    const value = values[field];
    const present = value !== undefined && value !== null && value !== "";
    if (present) {
      deps.forEach((name) => required.add(name));
    }
  }
  return [...required];
}
