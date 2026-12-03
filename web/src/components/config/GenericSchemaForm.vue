<script setup lang="ts">
import FieldSelect from "./FieldSelect.vue";
import type { Field } from "@/workflow/fields";
import type { NodeType } from "@/workflow/types";

type Hint = { widget?: string; label_zh?: string; help_zh?: string; example?: string; field_source?: string; advanced?: boolean };
type Col = { name: string; type: string; nullable?: boolean };

const props = defineProps<{
  modelValue: Record<string, unknown>;
  nodeType: NodeType;
  fieldsByPort: Record<string, Field[]>;
}>();
const emit = defineEmits<{ "update:modelValue": [Record<string, unknown>] }>();

const schema = props.nodeType.config_schema as
  | {
      properties?: Record<string, { type?: string | string[]; enum?: unknown[]; default?: unknown; items?: { type?: string; properties?: Record<string, unknown> } }>;
      required?: string[];
    }
  | undefined;
const hints = ((props.nodeType.ui_hints as { controls?: Record<string, Hint> } | undefined)?.controls ?? {}) as Record<string, Hint>;

function entries() {
  const propsMap = schema?.properties ?? {};
  const required = new Set(schema?.required ?? []);
  return Object.keys(propsMap).map((key) => ({
    key,
    hint: hints[key] ?? {},
    required: required.has(key),
    schema: propsMap[key] ?? {},
  }));
}

function fieldsFor(hint: Hint): Field[] {
  const port = hint.field_source || "in";
  return props.fieldsByPort[port] ?? props.fieldsByPort.in ?? [];
}

function patch(key: string, value: unknown): void {
  emit("update:modelValue", { ...props.modelValue, [key]: value });
}

function label(e: { key: string; hint: Hint }): string {
  return e.hint.label_zh || ({ path: "文件路径", header: "包含表头", columns: "声明字段", delimiter: "分隔符", encoding: "编码" } as Record<string, string>)[e.key] || e.key;
}

function isColumnArray(e: { key: string; schema: { type?: string | string[]; items?: { type?: string; properties?: Record<string, unknown> } } }): boolean {
  if (e.key === "columns") return true;
  const t = e.schema.type;
  const typ = Array.isArray(t) ? t[0] : t;
  return typ === "array" && Boolean(e.schema.items?.properties && "name" in (e.schema.items.properties ?? {}));
}

function columns(): Col[] {
  const raw = props.modelValue.columns;
  return Array.isArray(raw) ? (raw as Col[]) : [];
}

const types = ["VARCHAR", "INTEGER", "BIGINT", "DECIMAL(18,4)", "DECIMAL(18,2)", "DOUBLE", "BOOLEAN", "DATE", "TIMESTAMP"];
</script>

<template>
  <el-form label-position="top" data-testid="generic-schema-form">
    <template v-for="e in entries()" :key="e.key">
      <el-form-item v-if="!e.hint.advanced || modelValue[e.key] !== undefined" :label="label(e)" :required="e.required">
        <div :data-testid="'schema-' + e.key">
        <div v-if="isColumnArray(e)" class="cols">
          <div v-for="(col, i) in columns()" :key="i" class="col-row">
            <el-input :model-value="col.name" :data-testid="'column-name-' + i" placeholder="字段名，例如 sku" @update:model-value="patch('columns', columns().map((c, idx) => (idx === i ? { ...c, name: String($event) } : c)))" />
            <el-select :model-value="col.type" filterable allow-create default-first-option :data-testid="'column-type-' + i" @update:model-value="patch('columns', columns().map((c, idx) => (idx === i ? { ...c, type: String($event) } : c)))">
              <el-option v-for="ty in types" :key="ty" :label="ty" :value="ty" />
            </el-select>
            <el-checkbox :model-value="Boolean(col.nullable)" @update:model-value="patch('columns', columns().map((c, idx) => (idx === i ? { ...c, nullable: Boolean($event) } : c)))">可空</el-checkbox>
          </div>
          <el-button size="small" data-testid="add-column" @click="patch('columns', [...columns(), { name: '', type: 'VARCHAR' }])">添加字段</el-button>
        </div>
        <FieldSelect
          v-else-if="(e.hint.widget || '').includes('field-select') && !(e.hint.widget || '').includes('multi')"
          :model-value="String(modelValue[e.key] ?? '')"
          :fields="fieldsFor(e.hint)"
          :placeholder="e.hint.example"
          @update:model-value="patch(e.key, $event)"
        />
        <FieldSelect
          v-else-if="(e.hint.widget || '') === 'field-multi-select'"
          :model-value="(modelValue[e.key] as string[]) ?? []"
          :fields="fieldsFor(e.hint)"
          multiple
          :placeholder="e.hint.example"
          @update:model-value="patch(e.key, $event)"
        />
        <el-select
          v-else-if="e.schema.enum"
          :model-value="modelValue[e.key]"
          style="width: 100%"
          :placeholder="e.hint.example"
          :data-testid="'schema-' + e.key"
          @update:model-value="patch(e.key, $event)"
        >
          <el-option v-for="opt in e.schema.enum" :key="String(opt)" :label="String(opt)" :value="opt" />
        </el-select>
        <el-switch v-else-if="e.schema.type === 'boolean'" :model-value="Boolean(modelValue[e.key] ?? e.schema.default)" :data-testid="'schema-' + e.key" @update:model-value="patch(e.key, $event)" />
        <el-input-number v-else-if="e.schema.type === 'integer' || e.schema.type === 'number'" :model-value="Number(modelValue[e.key] ?? 0)" :data-testid="'schema-' + e.key" @update:model-value="patch(e.key, $event)" />
        <el-input v-else-if="e.schema.type === 'array'" type="textarea" :model-value="Array.isArray(modelValue[e.key]) ? (modelValue[e.key] as string[]).join(',') : ''" :placeholder="e.hint.example || '多个值用逗号分隔'" :data-testid="'schema-' + e.key" @update:model-value="patch(e.key, String($event).split(',').map((s) => s.trim()).filter(Boolean))" />
        <el-input v-else :model-value="String(modelValue[e.key] ?? '')" :placeholder="e.hint.example || (e.key === 'path' ? '例如 data/orders.csv' : '')" :type="e.hint.widget === 'password' ? 'password' : 'text'" @update:model-value="patch(e.key, $event)" />
        </div>
        <p v-if="e.hint.help_zh" class="help">{{ e.hint.help_zh }}</p>
      </el-form-item>
    </template>
  </el-form>
</template>

<style scoped>
.help { color: #909399; margin: 4px 0 0; font-size: 12px; }
.col-row { display: grid; grid-template-columns: 1fr 160px auto; gap: 8px; margin-bottom: 8px; align-items: center; }
</style>
