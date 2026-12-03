export type JsonValue =
  | string
  | number
  | boolean
  | null
  | JsonValue[]
  | { [key: string]: JsonValue };

export type JsonSchema = {
  $schema?: string;
  $id?: string;
  $comment?: string;
  title?: string;
  description?: string;
  type?: string | string[];
  enum?: JsonValue[];
  const?: JsonValue;
  properties?: Record<string, JsonSchema>;
  required?: string[];
  items?: JsonSchema;
  minItems?: number;
  maxItems?: number;
  minimum?: number;
  maximum?: number;
  exclusiveMinimum?: number;
  exclusiveMaximum?: number;
  minLength?: number;
  maxLength?: number;
  pattern?: string;
  default?: JsonValue;
  format?: string;
  examples?: JsonValue[];
  if?: JsonSchema;
  then?: JsonSchema;
  else?: JsonSchema;
  dependentRequired?: Record<string, string[]>;
  allOf?: JsonSchema[];
  additionalProperties?: boolean;
  [key: string]: unknown;
};

export type SchemaIssue = {
  path: string;
  code: string;
  message: string;
};

export type FieldKind = "string" | "number" | "integer" | "boolean" | "enum" | "object" | "array";

export type AnalyzedField = {
  path: string;
  name: string;
  title: string;
  description?: string;
  kind: FieldKind;
  enumValues?: JsonValue[];
  schema: JsonSchema;
  children?: AnalyzedField[];
  item?: AnalyzedField;
};

export type ConstCondition = {
  field: string;
  value: JsonValue;
};

export type ConditionalRule = {
  when: ConstCondition;
  thenRequired: string[];
  elseRequired: string[];
};

export type AnalyzeResult = {
  ok: boolean;
  issues: SchemaIssue[];
  title?: string;
  description?: string;
  root?: AnalyzedField;
  staticRequired: string[];
  conditionals: ConditionalRule[];
  dependentRequired: Record<string, string[]>;
};
