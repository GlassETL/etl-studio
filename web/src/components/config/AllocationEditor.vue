<script setup lang="ts">
import FieldSelect from "./FieldSelect.vue";
import type { Field } from "@/workflow/fields";

const props = defineProps<{ modelValue: Record<string, unknown>; amountFields: Field[]; weightFields: Field[] }>();
const emit = defineEmits<{ "update:modelValue": [Record<string, unknown>] }>();

function patch(part: Record<string, unknown>): void {
  emit("update:modelValue", {
    method: "average",
    precision: 2,
    remainder_strategy: "largest_remainder",
    zero_weight_strategy: "reject",
    unmatched_strategy: "reject",
    ...props.modelValue,
    ...part,
  });
}
</script>

<template>
  <div data-testid="allocation-editor">
    <p class="hint">按整数最大余额法分摊金额，避免浮点误差。请选择费用表字段和目标表字段。</p>
    <el-form label-position="top">
      <el-form-item label="费用编号字段" required>
        <FieldSelect :model-value="String(modelValue.source_id_field ?? '')" :fields="amountFields" testid="alloc-id" @update:model-value="patch({ source_id_field: $event })" />
      </el-form-item>
      <el-form-item label="金额字段" required>
        <FieldSelect :model-value="String(modelValue.amount_field ?? '')" :fields="amountFields" testid="alloc-amount" @update:model-value="patch({ amount_field: $event })" />
      </el-form-item>
      <el-form-item label="目标键字段" required>
        <FieldSelect :model-value="(modelValue.target_keys as string[]) ?? []" :fields="weightFields" multiple testid="alloc-targets" @update:model-value="patch({ target_keys: $event })" />
      </el-form-item>
      <el-form-item label="匹配键（如币种）">
        <FieldSelect :model-value="(modelValue.join_keys as string[]) ?? []" :fields="amountFields" multiple testid="alloc-join-keys" @update:model-value="patch({ join_keys: $event })" />
      </el-form-item>
      <el-form-item label="分摊方式" required>
        <el-select :model-value="modelValue.method" data-testid="alloc-method" style="width: 100%" @update:model-value="patch({ method: $event })">
          <el-option label="平均分摊" value="average" />
          <el-option label="按权重分摊" value="weighted" />
        </el-select>
      </el-form-item>
      <el-form-item v-if="modelValue.method === 'weighted'" label="权重字段">
        <FieldSelect :model-value="String(modelValue.weight_field ?? '')" :fields="weightFields" @update:model-value="patch({ weight_field: $event })" />
      </el-form-item>
      <el-form-item label="小数位" required>
        <el-input-number :model-value="Number(modelValue.precision ?? 2)" :min="0" :max="18" data-testid="alloc-precision" @update:model-value="patch({ precision: $event })" />
      </el-form-item>
      <p class="hint">尾差使用最大余额法补偿；权重为 0 或无法匹配的记录将被拒绝，不会悄悄丢掉金额。</p>
    </el-form>
  </div>
</template>

<style scoped>
.hint { color: #606266; }
</style>
