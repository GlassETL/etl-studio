<script setup lang="ts">
import { computed } from "vue";
import { Handle, Position, type NodeProps } from "@vue-flow/core";
import type { DemoPort } from "@/canvas/demo-nodes";

type OperatorData = {
  type: string;
  label: string;
  category: string;
  ports: DemoPort[];
};

const props = defineProps<NodeProps<OperatorData>>();

const inputs = computed(() => props.data.ports.filter((port) => port.direction === "in"));
const outputs = computed(() => props.data.ports.filter((port) => port.direction === "out"));

function portTop(index: number, total: number): string {
  if (total <= 1) return "50%";
  const span = 60;
  const start = 50 - span / 2;
  const step = span / (total - 1);
  return `${start + index * step}%`;
}
</script>

<template>
  <div class="operator-node" data-testid="operator-node">
    <Handle
      v-for="(port, index) in inputs"
      :id="port.id"
      :key="`in-${port.id}`"
      type="target"
      :position="Position.Left"
      :style="{ top: portTop(index, inputs.length) }"
    />
    <div class="node-type">{{ data.type }}</div>
    <div class="node-title">{{ data.label }}</div>
    <div class="operator-ports">
      <div class="port-list">
        <div v-for="port in inputs" :key="port.id">入: {{ port.name }}</div>
      </div>
      <div class="port-list" style="text-align: right">
        <div v-for="port in outputs" :key="port.id">出: {{ port.name }}</div>
      </div>
    </div>
    <Handle
      v-for="(port, index) in outputs"
      :id="port.id"
      :key="`out-${port.id}`"
      type="source"
      :position="Position.Right"
      :style="{ top: portTop(index, outputs.length) }"
    />
  </div>
</template>
