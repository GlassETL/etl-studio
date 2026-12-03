<script setup lang="ts">
import FieldSelect from "./FieldSelect.vue";
import type { Field } from "@/workflow/fields";

const props = defineProps<{
  modelValue: Record<string, unknown>;
  leftFields: Field[];
  rightFields: Field[];
}>();
const emit = defineEmits<{ "update:modelValue": [Record<string, unknown>] }>();

type Key = { left: string; right: string };

function keys(): Key[] {
  const raw = props.modelValue.keys;
  if (Array.isArray(raw) && raw.length) return raw as Key[];
  return [{ left: "", right: "" }];
}
function patch(part: Record<string, unknown>): void {
  emit("update:modelValue", { join_type: "inner", conflict: "suffix", keys: keys(), ...props.modelValue, ...part });
}
function setKey(i: number, part: Partial<Key>): void {
  const next = keys().map((k, idx) => (idx === i ? { ...k, ...part } : k));
  patch({ keys: next });
}
function addKey(): void {
  patch({ keys: [...keys(), { left: "", right: "" }] });
}
function removeKey(i: number): void {
  const next = keys().filter((_, idx) => idx !== i);
  patch({ keys: next.length ? next : [{ left: "", right: "" }] });
}
</script>

<template>
  <div data-testid="join-editor">
    <p class="hint">选择合并方式和连接键。需要按多个字段对齐时，请添加多组连接键，例如商品编码 + 地区。</p>
    <el-form label-position="top">
      <el-form-item label="合并方式" required>
        <el-select :model-value="modelValue.join_type" data-testid="join-type" style="width: 100%" @update:model-value="patch({ join_type: $event })">
          <el-option label="内连接（只保留匹配上的行）" value="inner" />
          <el-option label="左连接（保留左表全部）" value="left" />
          <el-option label="右连接（保留右表全部）" value="right" />
          <el-option label="全连接（两边都保留）" value="full" />
        </el-select>
      </el-form-item>
      <el-form-item label="连接键" required>
        <div v-for="(k, i) in keys()" :key="i" class="row">
          <FieldSelect :model-value="k.left" :fields="leftFields" testid="join-left-key" placeholder="左表字段" @update:model-value="setKey(i, { left: String($event || '') })" />
          <span>=</span>
          <FieldSelect :model-value="k.right" :fields="rightFields" testid="join-right-key" placeholder="右表字段" @update:model-value="setKey(i, { right: String($event || '') })" />
          <el-button text type="danger" @click="removeKey(i)">删除</el-button>
        </div>
        <el-button size="small" data-testid="join-add-key" @click="addKey">添加一组连接键</el-button>
      </el-form-item>
      <el-form-item label="左右表重名字段">
        <el-select :model-value="modelValue.conflict || 'suffix'" style="width: 100%" @update:model-value="patch({ conflict: $event })">
          <el-option label="右表字段加 _right 后缀" value="suffix" />
          <el-option label="右表字段加 right_ 前缀" value="prefix" />
          <el-option label="去掉右表重名列" value="drop_right" />
          <el-option label="发现重名就报错" value="error" />
        </el-select>
      </el-form-item>
    </el-form>
  </div>
</template>

<style scoped>
.hint { color: #606266; }
.row { display: grid; grid-template-columns: 1fr; gap: 8px; align-items: start; margin-bottom: 8px; }
</style>
