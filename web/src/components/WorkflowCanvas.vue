<script setup lang="ts">
import { VueFlow, useVueFlow, type Connection, type Edge, type Node } from "@vue-flow/core";
import OperatorNode from "./OperatorNode.vue";
import { NODE_DND_MIME, type DemoNodeType } from "@/canvas/demo-nodes";

const nodeTypes = { operator: OperatorNode };
const nodes = defineModel<Node[]>("nodes", { required: true });
const edges = defineModel<Edge[]>("edges", { required: true });
let seq = 1;

const { screenToFlowCoordinate, addNodes, addEdges } = useVueFlow();

function nextId(prefix: string): string {
  seq += 1;
  return `${prefix}-${seq}`;
}

function addDemoNode(item: DemoNodeType, position?: { x: number; y: number }): void {
  const id = nextId("node");
  addNodes({
    id,
    type: "operator",
    position: position ?? { x: 80 + (seq % 4) * 200, y: 80 + (seq % 3) * 90 },
    data: {
      type: item.type,
      label: item.label,
      category: item.category,
      ports: item.ports,
    },
  });
}

function onDragOver(event: DragEvent): void {
  event.preventDefault();
  if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
}

function onDrop(event: DragEvent): void {
  event.preventDefault();
  const raw = event.dataTransfer?.getData(NODE_DND_MIME);
  if (!raw) return;
  const item = JSON.parse(raw) as DemoNodeType;
  const position = screenToFlowCoordinate({ x: event.clientX, y: event.clientY });
  addDemoNode(item, position);
}

function isValidConnection(connection: Connection): boolean {
  if (!connection.source || !connection.target) return false;
  if (connection.source === connection.target) return false;
  return !edges.value.some(
    (edge) =>
      edge.source === connection.source &&
      edge.target === connection.target &&
      edge.sourceHandle === connection.sourceHandle &&
      edge.targetHandle === connection.targetHandle,
  );
}

function onConnect(connection: Connection): void {
  if (!isValidConnection(connection)) return;
  addEdges({
    id: nextId("edge"),
    source: connection.source,
    target: connection.target,
    sourceHandle: connection.sourceHandle,
    targetHandle: connection.targetHandle,
  });
}

defineExpose({ addDemoNode });
</script>

<template>
  <div class="canvas-wrap" data-testid="workflow-canvas" @dragover="onDragOver" @drop="onDrop">
    <VueFlow
      v-model:nodes="nodes"
      v-model:edges="edges"
      :node-types="nodeTypes"
      :default-viewport="{ x: 0, y: 0, zoom: 1 }"
      :min-zoom="0.4"
      :max-zoom="1.6"
      fit-view-on-init
      @connect="onConnect"
    >
      <div class="canvas-hint">将左侧演示节点拖入画布，或点击“添加到画布”。多端口节点可从命名端口连线。</div>
    </VueFlow>
  </div>
</template>

<style scoped>
.canvas-hint {
  position: absolute;
  left: 12px;
  top: 12px;
  z-index: 4;
  background: #fff;
  padding: 6px 8px;
  border-radius: 6px;
  font-size: 12px;
  color: #4b5563;
  pointer-events: none;
}
</style>
