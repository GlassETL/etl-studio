<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { api, type ApiError } from "@/api/client";
import { useSessionStore } from "@/stores/session";

type LNode = { id: string; kind: string; name: string; type?: string };
type LEdge = { from: string; to: string; kind: string; fields?: string[]; unknown?: boolean; note_zh?: string };
type Graph = { nodes: LNode[]; edges: LEdge[] };
type OM = { enabled: boolean; message: string };

const kindLabel: Record<string, string> = { workflow: "工作流", dataset: "数据集", file: "文件", connection: "连接", node: "节点" };
const session = useSessionStore();
const graph = ref<Graph>({ nodes: [], edges: [] });
const om = ref<OM | null>(null);
const error = ref("");
const selected = ref("");
const impact = ref<{ downstream: LNode[]; upstream: LNode[] } | null>(null);

const assets = computed(() => (graph.value.nodes ?? []).filter((n) => n.kind !== "node"));
const unknownEdges = computed(() => (graph.value.edges ?? []).filter((e) => e.unknown));
const nameOf = (id: string) => graph.value.nodes.find((n) => n.id === id)?.name ?? id;

async function load(): Promise<void> {
  if (!session.currentProjectId) return;
  error.value = "";
  try {
    const [g, o] = await Promise.all([
      api<Graph>(`/api/v1/projects/${session.currentProjectId}/lineage`),
      api<OM>("/api/v1/integrations/openmetadata"),
    ]);
    graph.value = g;
    om.value = o;
  } catch (e) {
    error.value = (e as ApiError).message ?? "读取血缘失败";
  }
}

async function loadImpact(id: string): Promise<void> {
  selected.value = id;
  const [kind, rest] = id.split(":");
  const assetId = rest ?? "";
  impact.value = await api(`/api/v1/projects/${session.currentProjectId}/impact?kind=${encodeURIComponent(kind)}&id=${encodeURIComponent(assetId)}`);
}

onMounted(load);
watch(() => session.currentProjectId, load);
</script>

<template>
  <main class="page" data-testid="lineage-page">
    <h2>数据血缘</h2>
    <p class="hint">根据工作流定义、数据集绑定和发布结果构建项目内血缘。SQL 等无法确定字段映射的步骤会明确标为未知，不会编造。OpenMetadata 为可选集成，未配置时核心功能不受影响。</p>
    <el-alert v-if="om" :title="om.message" :type="om.enabled ? 'info' : 'success'" show-icon :closable="false" class="gap" data-testid="om-status" />
    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" class="gap" />

    <h3>资产</h3>
    <el-table :data="assets" class="gap" data-testid="lineage-assets" empty-text="还没有可展示的资产。" highlight-current-row @row-click="(row: LNode) => loadImpact(row.id)">
      <el-table-column label="类型" width="120">
        <template #default="{ row }">{{ kindLabel[row.kind] || row.kind }}</template>
      </el-table-column>
      <el-table-column prop="name" label="名称" />
      <el-table-column prop="type" label="说明" />
    </el-table>

    <h3>依赖关系</h3>
    <el-table :data="graph.edges.filter((e) => e.kind !== 'contains')" size="small" class="gap" data-testid="lineage-edges">
      <el-table-column label="来源">
        <template #default="{ row }">{{ nameOf(row.from) }}</template>
      </el-table-column>
      <el-table-column label="去向">
        <template #default="{ row }">{{ nameOf(row.to) }}</template>
      </el-table-column>
      <el-table-column prop="kind" label="关系" width="100" />
      <el-table-column label="字段 / 说明">
        <template #default="{ row }">
          <span v-if="row.unknown" class="unknown">未知字段映射：{{ row.note_zh }}</span>
          <span v-else>{{ row.note_zh }} <template v-if="row.fields?.length">（{{ row.fields.join(", ") }}）</template></span>
        </template>
      </el-table-column>
    </el-table>

    <section v-if="unknownEdges.length" class="gap" data-testid="unknown-lineage">
      <h3>未知字段映射</h3>
      <p class="hint">以下步骤无法确定字段级血缘，已如实标注，不会用猜测填充。</p>
      <ul>
        <li v-for="(e, i) in unknownEdges" :key="i">{{ e.note_zh }}</li>
      </ul>
    </section>

    <section v-if="impact" class="gap" data-testid="impact-panel">
      <h3>影响分析：{{ nameOf(selected) }}</h3>
      <p>下游（将会受影响）：</p>
      <el-table :data="impact.downstream" size="small" empty-text="没有下游依赖。">
        <el-table-column label="类型" width="120">
          <template #default="{ row }">{{ kindLabel[row.kind] || row.kind }}</template>
        </el-table-column>
        <el-table-column prop="name" label="名称" />
      </el-table>
      <p>上游：</p>
      <el-table :data="impact.upstream" size="small" empty-text="没有上游依赖。">
        <el-table-column prop="name" label="名称" />
      </el-table>
    </section>
  </main>
</template>

<style scoped>
.page { padding: 24px; }
.hint { color: #606266; }
.gap { margin-top: 12px; }
.unknown { color: #c45656; }
</style>
