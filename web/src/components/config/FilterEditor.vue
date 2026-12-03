<script setup lang="ts">
import { computed } from "vue";
import FieldSelect from "./FieldSelect.vue";
import type { Field } from "@/workflow/fields";

type Cond =
  | { field: string; operator: string; value?: unknown }
  | { and: Cond[] }
  | { or: Cond[] }
  | { not: Cond };

const props = defineProps<{ modelValue: unknown; fields: Field[] }>();
const emit = defineEmits<{ "update:modelValue": [unknown] }>();

const ops = [
  { value: "eq", label: "等于" },
  { value: "ne", label: "不等于" },
  { value: "gt", label: "大于" },
  { value: "gte", label: "大于等于" },
  { value: "lt", label: "小于" },
  { value: "lte", label: "小于等于" },
  { value: "in", label: "属于" },
  { value: "not_in", label: "不属于" },
  { value: "like", label: "包含（模糊）" },
  { value: "is_null", label: "为空" },
  { value: "is_not_null", label: "不为空" },
];

const root = computed<Cond>(() => {
  const v = props.modelValue;
  if (v && typeof v === "object") return v as Cond;
  return { field: "", operator: "eq", value: "" };
});

function set(next: Cond): void {
  emit("update:modelValue", next);
}

function isLeaf(c: Cond): c is { field: string; operator: string; value?: unknown } {
  return "field" in c || "operator" in c;
}

function needsValue(op: string): boolean {
  return op !== "is_null" && op !== "is_not_null";
}

function asGroup(c: Cond, kind: "and" | "or"): Cond[] {
  if (kind === "and" && "and" in c) return c.and;
  if (kind === "or" && "or" in c) return c.or;
  return [];
}

function toAnd(): void {
  const cur = root.value;
  if ("and" in cur) return;
  set({ and: [isLeaf(cur) ? cur : { field: "", operator: "eq" }, { field: "", operator: "eq" }] });
}
function toOr(): void {
  const cur = root.value;
  if ("or" in cur) return;
  set({ or: [isLeaf(cur) ? cur : { field: "", operator: "eq" }, { field: "", operator: "eq" }] });
}
function toLeaf(): void {
  set({ field: "", operator: "eq", value: "" });
}
function updateLeaf(part: Record<string, unknown>): void {
  const cur = root.value;
  if (!isLeaf(cur)) return;
  set({ ...cur, ...part });
}
function updateGroup(kind: "and" | "or", i: number, child: Cond): void {
  const list = asGroup(root.value, kind).slice();
  list[i] = child;
  set(kind === "and" ? { and: list } : { or: list });
}
function addGroup(kind: "and" | "or"): void {
  set(kind === "and" ? { and: [...asGroup(root.value, "and"), { field: "", operator: "eq" }] } : { or: [...asGroup(root.value, "or"), { field: "", operator: "eq" }] });
}

function coerce(raw: string): unknown {
  if (raw === "") return "";
  if (raw === "true") return true;
  if (raw === "false") return false;
  if (/^-?\d+$/.test(raw)) return Number(raw);
  return raw;
}
</script>

<template>
  <div data-testid="filter-editor">
    <p class="hint">用表单设置保留哪些行，不必编写 SQL。可组合“并且 / 或者”。</p>
    <el-radio-group :model-value="'and' in root ? 'and' : 'or' in root ? 'or' : 'leaf'" @change="(v: string) => (v === 'and' ? toAnd() : v === 'or' ? toOr() : toLeaf())">
      <el-radio-button value="leaf">单条条件</el-radio-button>
      <el-radio-button value="and">同时满足（并且）</el-radio-button>
      <el-radio-button value="or">满足其一（或者）</el-radio-button>
    </el-radio-group>

    <div v-if="isLeaf(root)" class="row">
      <FieldSelect :model-value="root.field" :fields="fields" testid="filter-field" @update:model-value="updateLeaf({ field: $event })" />
      <el-select :model-value="root.operator" data-testid="filter-op" @update:model-value="updateLeaf({ operator: $event })">
        <el-option v-for="o in ops" :key="o.value" :label="o.label" :value="o.value" />
      </el-select>
      <el-input v-if="needsValue(root.operator)" :model-value="String(root.value ?? '')" data-testid="filter-value" placeholder="比较值，例如 0" @update:model-value="updateLeaf({ value: coerce($event) })" />
    </div>
    <div v-else class="group">
      <div v-for="(child, i) in asGroup(root, 'and' in root ? 'and' : 'or')" :key="i" class="row">
        <FieldSelect v-if="'field' in child" :model-value="child.field" :fields="fields" @update:model-value="updateGroup('and' in root ? 'and' : 'or', i, { ...child, field: String($event) })" />
        <el-select v-if="'operator' in child" :model-value="child.operator" @update:model-value="updateGroup('and' in root ? 'and' : 'or', i, { ...child, operator: String($event) })">
          <el-option v-for="o in ops" :key="o.value" :label="o.label" :value="o.value" />
        </el-select>
        <el-input v-if="'operator' in child && needsValue(child.operator)" :model-value="String(child.value ?? '')" @update:model-value="updateGroup('and' in root ? 'and' : 'or', i, { ...child, value: coerce($event) })" />
      </div>
      <el-button size="small" @click="addGroup('and' in root ? 'and' : 'or')">添加条件</el-button>
    </div>
  </div>
</template>


<style scoped>
.hint { color: #606266; }
.row { display: grid; grid-template-columns: 1fr; gap: 8px; margin-top: 8px; }
.group { margin-top: 8px; }
</style>
