<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { AnalyzedField, JsonSchema, SchemaIssue } from "@/schema/types";
import { analyzeSchema, resolveRequired } from "@/schema/analyze";
import { defaultObject, emptyValueFor, validateForm } from "@/schema/validate";
import { DEMO_FILTER_AGGREGATE_SCHEMA, DEMO_UNSUPPORTED_SCHEMA } from "@/schema/demo-schemas";

const schemaMode = ref<"demo" | "unsupported">("demo");
const currentSchema = computed<JsonSchema>(() =>
  schemaMode.value === "demo" ? DEMO_FILTER_AGGREGATE_SCHEMA : DEMO_UNSUPPORTED_SCHEMA,
);
const analysis = computed(() => analyzeSchema(currentSchema.value));
const values = ref<Record<string, unknown>>({});
const issues = ref<SchemaIssue[]>([]);
const submitted = ref(false);

const requiredFields = computed(() =>
  resolveRequired(
    values.value,
    analysis.value.staticRequired,
    analysis.value.conditionals,
    analysis.value.dependentRequired,
  ),
);

watch(
  analysis,
  (result) => {
    submitted.value = false;
    issues.value = result.issues;
    values.value = result.ok && result.root?.kind === "object" ? defaultObject(result.root) : {};
  },
  { immediate: true },
);

function isRequired(name: string): boolean {
  return requiredFields.value.includes(name);
}

function onValidate(): void {
  submitted.value = true;
  issues.value = analysis.value.ok ? validateForm(analysis.value, values.value) : analysis.value.issues;
}


function asString(value: unknown): string {
  return typeof value === "string" ? value : value == null ? "" : String(value);
}

function asNumber(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}

function asArray(value: unknown): unknown[] {
  return Array.isArray(value) ? value : [];
}

function asRecord(value: unknown): Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

function setArrayItem(field: AnalyzedField, index: number, next: unknown): void {
  const list = Array.isArray(values.value[field.name]) ? [...(values.value[field.name] as unknown[])] : [];
  list[index] = next;
  values.value = { ...values.value, [field.name]: list };
}

function addArrayItem(field: AnalyzedField): void {
  const list = Array.isArray(values.value[field.name]) ? [...(values.value[field.name] as unknown[])] : [];
  list.push(field.item ? emptyValueFor(field.item) : "");
  values.value = { ...values.value, [field.name]: list };
}

function removeArrayItem(field: AnalyzedField, index: number): void {
  const list = Array.isArray(values.value[field.name]) ? [...(values.value[field.name] as unknown[])] : [];
  list.splice(index, 1);
  values.value = { ...values.value, [field.name]: list };
}

function updateChild(parentName: string, key: string, next: unknown): void {
  values.value = { ...values.value, [parentName]: { ...asRecord(values.value[parentName]), [key]: next } };
}
</script>

<template>
  <div class="panel" data-testid="schema-form">
    <div class="panel-header">
      <span>动态 Schema 表单</span>
      <el-radio-group v-model="schemaMode" size="small" data-testid="schema-mode">
        <el-radio-button value="demo">示例 schema</el-radio-button>
        <el-radio-button value="unsupported">不支持特性</el-radio-button>
      </el-radio-group>
    </div>
    <div class="panel-body">
      <el-alert
        class="schema-notice"
        type="info"
        :closable="false"
        title="此 schema 仅用于前端验证，不是已存在的引擎节点 schema。"
      />

      <el-alert
        v-if="!analysis.ok"
        data-testid="schema-unsupported"
        type="error"
        :closable="false"
        title="当前 schema 包含不支持的特性，已拒绝渲染。"
      >
        <ul class="issue-list">
          <li v-for="issue in analysis.issues" :key="`${issue.path}-${issue.code}`">
            {{ issue.path || "/" }}：{{ issue.message }}
          </li>
        </ul>
      </el-alert>

      <el-form v-else label-position="top" data-testid="schema-form-body" @submit.prevent="onValidate">
        <template v-for="field in analysis.root?.children ?? []" :key="field.path">
          <el-form-item :label="field.title" :required="isRequired(field.name)">
            <el-input
              v-if="field.kind === 'string'"
              :model-value="asString(values[field.name])"
              :placeholder="field.description || field.title"
              :data-testid="`field-${field.name}`"
              @update:model-value="values[field.name] = $event"
            />
            <el-select
              v-else-if="field.kind === 'enum'"
              :model-value="values[field.name]"
              clearable
              :placeholder="`选择${field.title}`"
              :data-testid="`field-${field.name}`"
              style="width: 100%"
              @update:model-value="values[field.name] = $event"
            >
              <el-option
                v-for="option in field.enumValues"
                :key="String(option)"
                :label="String(option)"
                :value="option"
              />
            </el-select>
            <el-input-number
              v-else-if="field.kind === 'number' || field.kind === 'integer'"
              :model-value="asNumber(values[field.name])"
              :step="field.kind === 'integer' ? 1 : 0.1"
              controls-position="right"
              :data-testid="`field-${field.name}`"
              @update:model-value="values[field.name] = $event"
            />
            <el-switch
              v-else-if="field.kind === 'boolean'"
              :model-value="Boolean(values[field.name])"
              :data-testid="`field-${field.name}`"
              @update:model-value="values[field.name] = $event"
            />
            <div v-else-if="field.kind === 'object'">
              <div v-for="child in field.children ?? []" :key="child.path" style="margin-bottom: 8px">
                <div style="font-size: 12px; margin-bottom: 4px">{{ child.title }}</div>
                <el-input
                  v-if="child.kind === 'string'"
                  :model-value="asString(asRecord(values[field.name])[child.name])"
                  :data-testid="`field-${field.name}-${child.name}`"
                  @update:model-value="updateChild(field.name, child.name, $event)"
                />
                <el-select
                  v-else-if="child.kind === 'enum'"
                  :model-value="asRecord(values[field.name])[child.name]"
                  :data-testid="`field-${field.name}-${child.name}`"
                  style="width: 100%"
                  @update:model-value="updateChild(field.name, child.name, $event)"
                >
                  <el-option
                    v-for="option in child.enumValues"
                    :key="String(option)"
                    :label="String(option)"
                    :value="option"
                  />
                </el-select>
              </div>
            </div>
            <div v-else-if="field.kind === 'array'">
              <div
                v-for="(item, index) in asArray(values[field.name])"
                :key="`${field.name}-${index}`"
                style="display: flex; gap: 8px; margin-bottom: 8px; align-items: flex-start"
              >
                <el-input
                  v-if="field.item?.kind === 'string'"
                  :model-value="String(item ?? '')"
                  :data-testid="`field-${field.name}-${index}`"
                  @update:model-value="setArrayItem(field, index, $event)"
                />
                <div
                  v-else-if="field.item?.kind === 'object'"
                  style="flex: 1; border: 1px solid #eef0f3; border-radius: 8px; padding: 8px"
                >
                  <div v-for="child in field.item.children ?? []" :key="child.name" style="margin-bottom: 6px">
                    <div style="font-size: 12px; margin-bottom: 4px">{{ child.title }}</div>
                    <el-select
                      v-if="child.kind === 'enum'"
                      :model-value="asRecord(item)[child.name]"
                      style="width: 100%"
                      :data-testid="`field-${field.name}-${index}-${child.name}`"
                      @update:model-value="setArrayItem(field, index, { ...asRecord(item), [child.name]: $event })"
                    >
                      <el-option
                        v-for="option in child.enumValues"
                        :key="String(option)"
                        :label="String(option)"
                        :value="option"
                      />
                    </el-select>
                    <el-input
                      v-else
                      :model-value="asString(asRecord(item)[child.name])"
                      :data-testid="`field-${field.name}-${index}-${child.name}`"
                      @update:model-value="setArrayItem(field, index, { ...asRecord(item), [child.name]: $event })"
                    />
                  </div>
                </div>
                <el-button data-testid="array-remove" @click="removeArrayItem(field, index)">删除</el-button>
              </div>
              <el-button data-testid="array-add" @click="addArrayItem(field)">新增一项</el-button>
            </div>
          </el-form-item>
        </template>
        <el-button type="primary" data-testid="schema-validate" @click="onValidate">校验表单</el-button>
      </el-form>

      <el-alert
        v-if="submitted && analysis.ok && issues.length === 0"
        data-testid="schema-valid"
        style="margin-top: 12px"
        type="success"
        :closable="false"
        title="示例表单校验通过。这只证明前端渲染与校验，不代表引擎已接受该配置。"
      />
      <ul v-if="submitted && issues.length" class="issue-list" data-testid="schema-errors" style="margin-top: 12px">
        <li v-for="issue in issues" :key="`${issue.path}-${issue.code}`">
          {{ issue.path || "/" }}：{{ issue.message }}
        </li>
      </ul>
      <pre v-if="analysis.ok" class="form-json" data-testid="schema-json">{{ JSON.stringify(values, null, 2) }}</pre>
    </div>
  </div>
</template>
