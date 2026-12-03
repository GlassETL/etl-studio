<script setup lang="ts">
import { computed } from "vue";
import { Handle, Position, type NodeProps } from "@vue-flow/core";
import type { NodeType } from "@/workflow/types";

const props = defineProps<NodeProps<{ defId: string; type: string; title: string; catalog?: NodeType }>>();

const inputs = computed(() => props.data.catalog?.inputs ?? []);
const outputs = computed(() => props.data.catalog?.outputs ?? []);
</script>

<template>
  <div class="sfn" data-testid="studio-flow-node">
    <div class="ports in">
      <div v-for="p in inputs" :key="'i' + p.name" class="port">
        <Handle :id="p.name" type="target" :position="Position.Left" :data-testid="'port-in-' + p.name" />
        <span>入: {{ p.title_zh || p.name }}</span>
      </div>
    </div>
    <div class="title">{{ data.title }}</div>
    <div class="type">{{ data.type }}</div>
    <div class="ports out">
      <div v-for="p in outputs" :key="'o' + p.name" class="port right">
        <span>出: {{ p.title_zh || p.name }}</span>
        <Handle :id="p.name" type="source" :position="Position.Right" :data-testid="'port-out-' + p.name" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.sfn {
  background: #fff;
  border: 1px solid #c0c4cc;
  border-radius: 8px;
  min-width: 160px;
  padding: 8px 12px;
  font-size: 12px;
}
.title {
  font-weight: 600;
  text-align: center;
}
.type {
  color: #909399;
  text-align: center;
  margin-bottom: 4px;
}
.ports {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.port {
  display: flex;
  align-items: center;
  gap: 6px;
  position: relative;
  min-height: 16px;
}
.port.right {
  justify-content: flex-end;
}
</style>
