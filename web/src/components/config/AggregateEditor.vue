<script setup lang="ts">
import FieldSelect from "./FieldSelect.vue";
import type { Field } from "@/workflow/fields";

type Agg = { field?: string; function: string; alias: string };

const props = defineProps<{ modelValue: Record<string, unknown>; fields: Field[] }>();
const emit = defineEmits<{ "update:modelValue": [Record<string, unknown>] }>();

const fns = [
  { value: "sum", label: "求和" },
  { value: "count", label: "计数" },
  { value: "count_distinct", label: "去重计数" },
  { value: "avg", label: "平均" },
  { value: "min", label: "最小" },
  { value: "max", label: "最大" },
];

function aggs(): Agg[] {
  const raw = props.modelValue.aggregations;
  if (Array.isArray(raw) && raw.length) return raw as Agg[];
  return [{ field: "", function: "sum", alias: "" }];
}
function groups(): string[] {
  return Array.isArray(props.modelValue.group_by) ? (props.modelValue.group_by as string[]) : [];
}
function patch(part: Record<string, unknown>): void {
  emit("update:modelValue", { ...props.modelValue, ...part });
}
</script>

<template>
  <div data-testid="aggregate-editor">
    <p class="hint">选择分组字段和汇总方式。例如按商品编码对销量求和。</p>
    <el-form label-position="top">
      <el-form-item label="分组字段">
        <FieldSelect :model-value="groups()" :fields="fields" multiple testid="agg-group" @update:model-value="patch({ group_by: $event })" />
      </el-form-item>
      <el-form-item label="汇总指标" required>
        <div v-for="(a, i) in aggs()" :key="i" class="row">
          <FieldSelect :model-value="a.field" :fields="fields" placeholder="字段（计数可不选）" @update:model-value="patch({ aggregations: aggs().map((x, idx) => (idx === i ? { ...x, field: String($event || '') } : x)) })" />
          <el-select :model-value="a.function" @update:model-value="patch({ aggregations: aggs().map((x, idx) => (idx === i ? { ...x, function: String($event) } : x)) })">
            <el-option v-for="f in fns" :key="f.value" :label="f.label" :value="f.value" />
          </el-select>
          <el-input :model-value="a.alias" placeholder="结果列名，例如 sales" @update:model-value="patch({ aggregations: aggs().map((x, idx) => (idx === i ? { ...x, alias: String($event) } : x)) })" />
        </div>
        <el-button size="small" @click="patch({ aggregations: [...aggs(), { function: 'sum', alias: '', field: '' }] })">添加指标</el-button>
      </el-form-item>
    </el-form>
  </div>
</template>

<style scoped>
.hint { color: #606266; }
.row { display: grid; grid-template-columns: 1fr 140px 1fr; gap: 8px; margin-bottom: 8px; }
</style>
