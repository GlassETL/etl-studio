<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRoute } from "vue-router";
import { VueFlow, type Connection, type Edge, type Node, type NodeTypesObject } from "@vue-flow/core";
import { api, type ApiError } from "@/api/client";
import StudioFlowNode from "@/components/StudioFlowNode.vue";
import NodeConfigPanel from "@/components/config/NodeConfigPanel.vue";
import PreviewPanel from "@/components/config/PreviewPanel.vue";
import { emptyLayout, emptyWorkflow, newNodeId } from "@/workflow/defaults";
import { definitionHasNoLayout, validateEdge } from "@/workflow/edge-rules";
import { emptyConfigIssues } from "@/workflow/fields";
import type { Draft, EngineEdge, EngineWorkflow, LayoutDoc, NodeType } from "@/workflow/types";

const route = useRoute();
const workflowId = computed(() => String(route.params.id));
const catalog = ref<NodeType[]>([]);
const draft = ref<Draft | null>(null);
const definition = ref<EngineWorkflow>(emptyWorkflow("未命名工作流"));
const layout = ref<LayoutDoc>(emptyLayout());
const nodes = ref<Node[]>([]);
const edges = ref<Edge[]>([]);
const error = ref("");
const notice = ref("");
const saving = ref(false);
const nodeTypes: NodeTypesObject = { studio: StudioFlowNode };
const history = ref<{ def: EngineWorkflow; layout: LayoutDoc }[]>([]);
const future = ref<{ def: EngineWorkflow; layout: LayoutDoc }[]>([]);
const selectedId = ref("");
const publishing = ref(false);

const selectedNode = computed(() => definition.value.nodes.find((n) => n.id === selectedId.value));

function cloneState<T>(v: T): T {
  return JSON.parse(JSON.stringify(v)) as T;
}

const paletteGroups = computed(() => {
  const map = new Map<string, NodeType[]>();
  for (const t of catalog.value) {
    const g = t.ui_hints?.palette_group_zh || t.category || "其他";
    if (!map.has(g)) map.set(g, []);
    map.get(g)!.push(t);
  }
  return [...map.entries()];
});

function lookup(type: string, version: number): NodeType | undefined {
  return catalog.value.find((t) => t.type === type && t.version === version) ?? catalog.value.find((t) => t.type === type);
}

function snapshot(): void {
  history.value.push({ def: cloneState(definition.value), layout: cloneState(layout.value) });
  if (history.value.length > 50) history.value.shift();
  future.value = [];
}

function titleOf(t: NodeType): string {
  return t.title_zh || t.title || t.type;
}

function toFlow(): void {
  const pos = new Map(layout.value.nodes.map((n) => [n.id, n]));
  nodes.value = definition.value.nodes.map((n, i) => {
    const p = pos.get(n.id);
    const typ = lookup(n.type, n.version);
    return {
      id: n.id,
      type: "studio",
      position: { x: p?.x ?? 80 + (i % 4) * 220, y: p?.y ?? 80 + Math.floor(i / 4) * 140 },
      data: { defId: n.id, type: n.type, title: typ ? titleOf(typ) : n.type, catalog: typ },
    };
  });
  edges.value = definition.value.edges.map((e, i) => ({
    id: `e-${i}-${e.source}-${e.source_port}-${e.target}-${e.target_port}`,
    source: e.source,
    target: e.target,
    sourceHandle: e.source_port,
    targetHandle: e.target_port,
  }));
}

function fromFlow(): void {
  layout.value = {
    nodes: nodes.value.map((n) => ({ id: n.id, x: n.position.x, y: n.position.y })),
  };
}

function addFromPalette(t: NodeType, position?: { x: number; y: number }): void {
  try {
    snapshot();
    const nodes = definition.value.nodes ?? [];
    const used = new Set(nodes.map((n) => n.id));
    const id = newNodeId(t.type, used);
    const nextNodes = [...nodes, { id, type: t.type, version: t.version || 1, config: {} }];
    const nextLayout = [...(layout.value.nodes ?? []), { id, x: position?.x ?? 120 + nextNodes.length * 24, y: position?.y ?? 80 }];
    definition.value = { ...definition.value, nodes: nextNodes };
    layout.value = { ...layout.value, nodes: nextLayout };
    toFlow();
    notice.value = `已添加节点 ${id}`;
    error.value = "";
  } catch (e) {
    error.value = e instanceof Error ? e.message : "添加节点失败";
  }
}

function onDrop(ev: DragEvent): void {
  ev.preventDefault();
  const raw = ev.dataTransfer?.getData("application/etl-node");
  if (!raw) return;
  const t = JSON.parse(raw) as NodeType;
  const bounds = (ev.currentTarget as HTMLElement).getBoundingClientRect();
  addFromPalette(t, { x: ev.clientX - bounds.left - 40, y: ev.clientY - bounds.top - 20 });
}

function handleConnect(conn: Connection): void {
  const edge: EngineEdge = {
    source: conn.source,
    source_port: conn.sourceHandle || "out",
    target: conn.target,
    target_port: conn.targetHandle || "in",
  };
  const issue = validateEdge(definition.value, catalog.value, edge);
  if (issue) {
    error.value = issue.message;
    return;
  }
  snapshot();
  error.value = "";
  definition.value.edges.push(edge);
  toFlow();
}


function undo(): void {
  const prev = history.value.pop();
  if (!prev) return;
  future.value.push({ def: cloneState(definition.value), layout: cloneState(layout.value) });
  definition.value = prev.def;
  layout.value = prev.layout;
  toFlow();
}

function redo(): void {
  const next = future.value.pop();
  if (!next) return;
  history.value.push({ def: cloneState(definition.value), layout: cloneState(layout.value) });
  definition.value = next.def;
  layout.value = next.layout;
  toFlow();
}

async function load(): Promise<void> {
  error.value = "";
  const [types, d] = await Promise.all([
    api<{ items: NodeType[] }>("/api/v1/nodes"),
    api<Draft>(`/api/v1/workflows/${workflowId.value}/draft`),
  ]);
  catalog.value = types.items ?? [];
  draft.value = d;
  definition.value = { ...emptyWorkflow(d.definition?.name || "未命名工作流"), ...d.definition, nodes: d.definition?.nodes ?? [], edges: d.definition?.edges ?? [] };
  layout.value = d.layout?.nodes ? d.layout : emptyLayout();
  toFlow();
}

async function save(): Promise<void> {
  saving.value = true;
  error.value = "";
  notice.value = "";
  fromFlow();
  if (!definitionHasNoLayout(definition.value)) {
    error.value = "执行定义里不能包含布局坐标，请只把位置保存在布局中";
    saving.value = false;
    return;
  }
  try {
    const saved = await api<Draft>(`/api/v1/workflows/${workflowId.value}/draft`, {
      method: "PUT",
      body: JSON.stringify({ revision: draft.value?.revision ?? 1, definition: definition.value, layout: layout.value }),
    });
    draft.value = saved;
    notice.value = "草稿已保存。布局与执行定义已分开存储。";
  } catch (e) {
    error.value = (e as ApiError).message ?? "保存失败";
    if ((e as ApiError).code === "REVISION_CONFLICT") notice.value = "请先重新加载草稿再保存，以免覆盖他人修改。";
  } finally {
    saving.value = false;
  }
}

async function validateNow(): Promise<void> {
  error.value = "";
  notice.value = "";
  await save();
  const res = await api<{ ok: boolean; message: string }>(`/api/v1/workflows/${workflowId.value}/validate`, { method: "POST" });
  if (res.ok) notice.value = "工作流已通过引擎校验。";
  else error.value = res.message || "校验未通过";
}

function selectNode(id: string): void {
  selectedId.value = id;
}

function onNodeClick(ev: { node?: Node }): void {
  if (ev.node?.id) selectedId.value = ev.node.id;
}

function updateSelectedConfig(cfg: Record<string, unknown>): void {
  const id = selectedId.value;
  if (!id) return;
  definition.value = {
    ...definition.value,
    nodes: definition.value.nodes.map((n) => (n.id === id ? { ...n, config: cfg } : n)),
  };
}

async function publishNow(): Promise<void> {
  publishing.value = true;
  error.value = "";
  notice.value = "";
  try {
    await save();
    if (error.value) return;
    const issues: string[] = [];
    for (const n of definition.value.nodes) {
      for (const m of emptyConfigIssues(n.type, n.config ?? {})) issues.push(`${n.id}：${m}`);
    }
    if (issues.length) {
      error.value = issues.join("；");
      return;
    }
    const ver = await api<{ version?: number }>(`/api/v1/workflows/${workflowId.value}/publish`, { method: "POST" });
    notice.value = ver.version ? `已发布版本 ${ver.version}。` : "已发布新版本。";
  } catch (e) {
    error.value = (e as ApiError).message ?? "发布失败";
  } finally {
    publishing.value = false;
  }
}

function exportDefinition(): void {
  fromFlow();
  const blob = new Blob([JSON.stringify(definition.value, null, 2)], { type: "application/json" });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = `${definition.value.workflow_id || "workflow"}.json`;
  a.click();
  URL.revokeObjectURL(a.href);
}

onMounted(load);
</script>

<template>
  <div class="editor" data-testid="workflow-editor">
    <header class="bar">
      <strong>{{ definition.name }}</strong>
      <span class="rev">草稿修订 {{ draft?.revision ?? "—" }}</span>
      <el-button data-testid="wf-undo" @click="undo">撤销</el-button>
      <el-button data-testid="wf-redo" @click="redo">重做</el-button>
      <el-button type="primary" :loading="saving" data-testid="wf-save" @click="save">保存草稿</el-button>
      <el-button data-testid="wf-validate" @click="validateNow">校验</el-button>
      <el-button type="success" :loading="publishing" data-testid="wf-publish" @click="publishNow">发布</el-button>
      <el-button data-testid="wf-export" @click="exportDefinition">导出执行 JSON</el-button>
    </header>
    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" data-testid="wf-error" />
    <el-alert v-if="notice" :title="notice" type="success" show-icon :closable="false" data-testid="wf-notice" />
    <el-splitter class="body">
      <el-splitter-panel :size="240" :min="180">
        <div class="palette" data-testid="node-palette">
          <h3>节点库</h3>
          <p class="hint">拖到画布或点击添加，再在右侧用表单配置节点。不必手写 SQL 或 JSON。</p>
          <div v-for="[group, list] in paletteGroups" :key="group" class="group">
            <h4>{{ group }}</h4>
            <div
              v-for="t in list"
              :key="t.type + t.version"
              class="item"
              :data-testid="'palette-' + t.type.replaceAll('.', '-')"
            >
              <div
                class="drag"
                draggable="true"
                title="拖到画布"
                @dragstart="(e) => e.dataTransfer?.setData('application/etl-node', JSON.stringify(t))"
              >{{ titleOf(t) }}</div>
              <button type="button" class="add-btn" :data-testid="'add-' + t.type.replaceAll('.', '-')" @click.stop="addFromPalette(t)">添加到画布</button>
            </div>
          </div>
        </div>
      </el-splitter-panel>
      <el-splitter-panel>
        <div class="canvas-wrap">
          <div class="inventory" data-testid="canvas-inventory">
            已添加 {{ definition.nodes.length }} 个节点
            <button
              v-for="n in definition.nodes"
              :key="n.id"
              type="button"
              class="chip"
              :class="{ active: selectedId === n.id }"
              data-testid="canvas-node-item"
              @click="selectNode(n.id)"
            >{{ n.id }}（{{ n.type }}）</button>
          </div>
          <div class="canvas" data-testid="workflow-canvas" @dragover.prevent @drop="onDrop">
            <VueFlow v-model:nodes="nodes" v-model:edges="edges" :node-types="nodeTypes" :default-viewport="{ x: 0, y: 0, zoom: 1 }" fit-view-on-init @connect="handleConnect" @node-click="onNodeClick" />
          </div>
          <PreviewPanel :workflow-id="workflowId" :node-id="selectedId" port="out" />
        </div>
      </el-splitter-panel>
      <el-splitter-panel :size="320" :min="240">
        <NodeConfigPanel
          v-if="selectedNode"
          :node="selectedNode"
          :workflow="definition"
          :catalog="catalog"
          @update:config="updateSelectedConfig"
        />
        <p v-else class="hint pad" data-testid="config-placeholder">请选择一个节点，在表单中配置字段和规则。</p>
      </el-splitter-panel>
    </el-splitter>
  </div>
</template>

<style scoped>
.editor { display: flex; flex-direction: column; height: calc(100vh - 56px); background: #fff; }
.bar { display: flex; align-items: center; gap: 8px; padding: 8px 16px; border-bottom: 1px solid #ebeef5; }
.rev { color: #909399; }
.body { flex: 1; min-height: 0; height: auto; }
.palette { padding: 12px; height: 100%; overflow: auto; }
.canvas-wrap { display: flex; flex-direction: column; height: 100%; min-height: 520px; }
.inventory { padding: 8px 12px; border-bottom: 1px solid #ebeef5; font-size: 13px; }
.add-btn { border: 1px solid #dcdfe6; background: #fff; border-radius: 4px; padding: 4px 8px; cursor: pointer; }
.chip { display: inline-block; margin-left: 8px; background: #f0f2f5; padding: 2px 8px; border-radius: 10px; border: 1px solid transparent; cursor: pointer; font: inherit; }
.chip.active { background: #ecf5ff; border-color: #409eff; color: #409eff; }
.pad { padding: 16px; }
.canvas { flex: 1; min-height: 480px; }
.canvas :deep(.vue-flow) { width: 100%; height: 100%; min-height: 480px; }
.hint { color: #909399; font-size: 12px; }
.item { border: 1px solid #ebeef5; border-radius: 6px; padding: 8px; margin-bottom: 8px; display: flex; justify-content: space-between; gap: 8px; align-items: center; }
.group h4 { margin: 8px 0; }
</style>
