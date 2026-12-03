<script setup lang="ts">
import { computed } from "vue";
import type { Field } from "@/workflow/fields";

const props = defineProps<{
  modelValue?: string | string[];
  fields: Field[];
  multiple?: boolean;
  placeholder?: string;
  testid?: string;
}>();
const emit = defineEmits<{ "update:modelValue": [string | string[] | undefined] }>();

const missing = computed(() => {
  const values = Array.isArray(props.modelValue) ? props.modelValue : props.modelValue ? [props.modelValue] : [];
  const set = new Set(props.fields.map((f) => f.name));
  if (set.size === 0) return [];
  return values.filter((v) => v && !set.has(v));
});
</script>

<template>
  <div :data-testid="testid || 'field-select'">
    <el-select
      :model-value="modelValue"
      :multiple="multiple"
      filterable
      clearable
      allow-create
      default-first-option
      :placeholder="placeholder || '请选择字段'"
      style="width: 100%"
      @update:model-value="emit('update:modelValue', $event)"
    >
      <el-option v-for="f in fields" :key="f.name" :label="f.type ? `${f.name}（${f.type}）` : f.name" :value="f.name" />
    </el-select>
    <p v-for="name in missing" :key="name" class="stale" :data-testid="(testid || 'field') + '-stale'">
      字段「{{ name }}」在当前输入中不存在，可能已被上游删除或改名
    </p>
  </div>
</template>

<style scoped>
.stale {
  color: #c45656;
  margin: 4px 0 0;
  font-size: 12px;
}
</style>
