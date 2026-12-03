<script setup lang="ts">
import { computed } from "vue";
import type { EngineNode, EngineWorkflow, NodeType } from "@/workflow/types";
import { emptyConfigIssues, inputFieldsByPort, staleFields } from "@/workflow/fields";
import FilterEditor from "./FilterEditor.vue";
import JoinEditor from "./JoinEditor.vue";
import AggregateEditor from "./AggregateEditor.vue";
import AllocationEditor from "./AllocationEditor.vue";
import ExpressionEditor from "./ExpressionEditor.vue";
import GenericSchemaForm from "./GenericSchemaForm.vue";

const props = defineProps<{
  node: EngineNode;
  workflow: EngineWorkflow;
  catalog: NodeType[];
}>();
const emit = defineEmits<{ "update:config": [Record<string, unknown>] }>();

const typ = computed(() => props.catalog.find((t) => t.type === props.node.type && t.version === props.node.version) ?? props.catalog.find((t) => t.type === props.node.type));
const fieldsByPort = computed(() => inputFieldsByPort(props.workflow, props.catalog, props.node.id));
const stale = computed(() => staleFields(props.node.type, props.node.config ?? {}, fieldsByPort.value));
const emptyIssues = computed(() => emptyConfigIssues(props.node.type, props.node.config ?? {}));

function title(): string {
  return typ.value?.title_zh || typ.value?.title || props.node.type;
}
</script>

<template>
  <aside class="panel" data-testid="node-config-panel">
    <h3>{{ title() }}</h3>
    <p class="sub">节点 {{ node.id }} · {{ node.type }}</p>
    <el-alert v-for="s in stale" :key="s.path" :title="s.message" type="warning" show-icon :closable="false" class="gap" data-testid="stale-field" />
    <el-alert v-for="m in emptyIssues" :key="m" :title="m" type="info" show-icon :closable="false" class="gap" data-testid="empty-config" />

    <FilterEditor
      v-if="node.type === 'transform.filter'"
      :model-value="node.config.condition"
      :fields="fieldsByPort.in ?? []"
      @update:model-value="emit('update:config', { ...node.config, condition: $event })"
    />
    <JoinEditor
      v-else-if="node.type === 'transform.join'"
      :model-value="node.config"
      :left-fields="fieldsByPort.left ?? []"
      :right-fields="fieldsByPort.right ?? []"
      @update:model-value="emit('update:config', $event)"
    />
    <AggregateEditor
      v-else-if="node.type === 'transform.aggregate'"
      :model-value="node.config"
      :fields="fieldsByPort.in ?? []"
      @update:model-value="emit('update:config', $event)"
    />
    <AllocationEditor
      v-else-if="node.type === 'transform.allocation'"
      :model-value="node.config"
      :amount-fields="fieldsByPort.amounts ?? []"
      :weight-fields="fieldsByPort.weights ?? []"
      @update:model-value="emit('update:config', $event)"
    />
    <ExpressionEditor
      v-else-if="node.type === 'transform.expression'"
      :model-value="node.config"
      :fields="fieldsByPort.in ?? []"
      @update:model-value="emit('update:config', $event)"
    />
    <GenericSchemaForm
      v-else-if="typ"
      :model-value="node.config"
      :node-type="typ"
      :fields-by-port="fieldsByPort"
      @update:model-value="emit('update:config', $event)"
    />
    <p v-else class="sub">没有可用的表单定义。</p>
  </aside>
</template>

<style scoped>
.panel { padding: 12px; height: 100%; overflow: auto; }
.sub { color: #909399; }
.gap { margin: 8px 0; }
</style>
