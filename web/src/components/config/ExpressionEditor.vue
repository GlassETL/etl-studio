<script setup lang="ts">
import { ref } from "vue";
import FieldSelect from "./FieldSelect.vue";
import type { Field } from "@/workflow/fields";

type Arg = { field: string } | { value: unknown } | { op: string; args: Arg[] };
type Row = { alias: string; expression: Arg | string };

const props = defineProps<{ modelValue: Record<string, unknown>; fields: Field[] }>();
const emit = defineEmits<{ "update:modelValue": [Record<string, unknown>] }>();
const advanced = ref<string[]>([]);

const ops = [
  { value: "add", label: "相加" },
  { value: "sub", label: "相减" },
  { value: "mul", label: "相乘" },
  { value: "div", label: "相除" },
  { value: "abs", label: "绝对值" },
  { value: "round", label: "四舍五入" },
  { value: "coalesce", label: "空值回退" },
  { value: "concat", label: "拼接文本" },
  { value: "lower", label: "转小写" },
  { value: "upper", label: "转大写" },
  { value: "trim", label: "去空格" },
];

function rows(): Row[] {
  const raw = props.modelValue.expressions;
  if (Array.isArray(raw) && raw.length) return raw as Row[];
  return [{ alias: "", expression: { op: "mul", args: [{ field: "" }, { value: 1 }] } }];
}
function patch(part: Record<string, unknown>): void {
  emit("update:modelValue", { keep_input_columns: true, ...props.modelValue, ...part });
}
function asOp(expr: Row["expression"]): { op: string; args: Arg[] } {
  if (expr && typeof expr === "object" && "op" in expr) return expr as { op: string; args: Arg[] };
  return { op: "add", args: [{ field: "" }] };
}
function argField(arg: Arg | undefined): string {
  return arg && typeof arg === "object" && "field" in arg ? String(arg.field) : "";
}
</script>

<template>
  <div data-testid="expression-editor">
    <p class="hint">点选字段和常用函数生成计算列。高级用户可展开后查看结构化表达式，主路径不必手写公式。</p>
    <el-checkbox :model-value="modelValue.keep_input_columns !== false" @update:model-value="patch({ keep_input_columns: $event })">保留原有列</el-checkbox>
    <div v-for="(row, i) in rows()" :key="i" class="row">
      <el-input :model-value="row.alias" placeholder="新列名，例如 amount" @update:model-value="patch({ expressions: rows().map((x, idx) => (idx === i ? { ...x, alias: String($event) } : x)) })" />
      <el-select :model-value="asOp(row.expression).op" @update:model-value="patch({ expressions: rows().map((x, idx) => (idx === i ? { ...x, expression: { op: String($event), args: asOp(x.expression).args } } : x)) })">
        <el-option v-for="o in ops" :key="o.value" :label="o.label" :value="o.value" />
      </el-select>
      <FieldSelect
        :model-value="argField(asOp(row.expression).args[0])"
        :fields="fields"
        placeholder="第一个字段"
        @update:model-value="patch({ expressions: rows().map((x, idx) => (idx === i ? { ...x, expression: { op: asOp(x.expression).op, args: [{ field: String($event || '') }, ...asOp(x.expression).args.slice(1)] } } : x)) })"
      />
      <el-input
        :model-value="String((asOp(row.expression).args[1] && 'value' in (asOp(row.expression).args[1] as object) ? (asOp(row.expression).args[1] as { value: unknown }).value : '') ?? '')"
        placeholder="可选常数，例如 1.13"
        @update:model-value="patch({ expressions: rows().map((x, idx) => (idx === i ? { ...x, expression: { op: asOp(x.expression).op, args: [asOp(x.expression).args[0] ?? { field: '' }, { value: $event }] } } : x)) })"
      />
    </div>
    <el-button size="small" @click="patch({ expressions: [...rows(), { alias: '', expression: { op: 'add', args: [{ field: '' }] } }] })">添加计算列</el-button>
    <el-collapse v-model="advanced" class="adv">
      <el-collapse-item title="高级：查看将写入引擎的表达式结构" name="adv">
        <pre>{{ JSON.stringify(modelValue.expressions ?? [], null, 2) }}</pre>
      </el-collapse-item>
    </el-collapse>
  </div>
</template>

<style scoped>
.hint { color: #606266; }
.row { display: grid; grid-template-columns: 1fr 140px 1fr 1fr; gap: 8px; margin: 8px 0; }
.adv { margin-top: 12px; }
pre { background: #f5f7fa; padding: 8px; font-size: 12px; }
</style>
