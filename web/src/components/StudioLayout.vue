<script setup lang="ts">
import { ref } from "vue";
import type { Edge, Node } from "@vue-flow/core";
import NodePalette from "./NodePalette.vue";
import WorkflowCanvas from "./WorkflowCanvas.vue";
import SchemaForm from "./SchemaForm.vue";
import SsePanel from "./SsePanel.vue";
import { DEMO_NODE_TYPES, type DemoNodeType } from "@/canvas/demo-nodes";

const nodes = ref<Node[]>([]);
const edges = ref<Edge[]>([]);
const canvasRef = ref<{ addDemoNode: (item: DemoNodeType) => void } | null>(null);
const bottomTab = ref("form");

function onAdd(item: DemoNodeType): void {
  canvasRef.value?.addDemoNode(item);
}

function addJoinExample(): void {
  const source = DEMO_NODE_TYPES.find((item) => item.type === "demo.source.csv");
  const join = DEMO_NODE_TYPES.find((item) => item.type === "demo.transform.join");
  const sink = DEMO_NODE_TYPES.find((item) => item.type === "demo.sink.parquet");
  if (source) canvasRef.value?.addDemoNode(source);
  if (join) canvasRef.value?.addDemoNode(join);
  if (sink) canvasRef.value?.addDemoNode(sink);
}
</script>

<template>
  <div class="studio-shell" data-testid="studio-shell">
    <header class="studio-header">
      <div class="verification-banner">
        <strong>ETL Studio 前端技术验证</strong>
        <span data-testid="m0-notice">小型验证应用，不是完整 Studio。引擎目前只完成 M0，页面中的预览、执行、恢复与指标均为演示或夹具，未对接真实引擎能力。</span>
      </div>
      <el-button data-testid="add-join-example" @click="addJoinExample">添加多端口示例</el-button>
    </header>
    <main class="studio-body">
      <el-splitter class="main-splitter" data-testid="main-splitter">
        <el-splitter-panel :size="260" :min="180" :max="420" collapsible>
          <NodePalette @add="onAdd" />
        </el-splitter-panel>
        <el-splitter-panel :min="360">
          <el-splitter layout="vertical" data-testid="vertical-splitter">
            <el-splitter-panel :min="200">
              <WorkflowCanvas ref="canvasRef" v-model:nodes="nodes" v-model:edges="edges" />
            </el-splitter-panel>
            <el-splitter-panel :size="320" :min="180" collapsible>
              <el-tabs v-model="bottomTab" class="bottom-tabs">
                <el-tab-pane label="动态表单" name="form">
                  <SchemaForm />
                </el-tab-pane>
                <el-tab-pane label="SSE 重连" name="sse">
                  <SsePanel />
                </el-tab-pane>
              </el-tabs>
            </el-splitter-panel>
          </el-splitter>
        </el-splitter-panel>
      </el-splitter>
    </main>
  </div>
</template>

<style scoped>
.main-splitter,
.bottom-tabs {
  height: 100%;
}

.bottom-tabs :deep(.el-tabs__content) {
  height: calc(100% - 40px);
  overflow: auto;
}

.bottom-tabs :deep(.el-tab-pane) {
  height: 100%;
}
</style>
