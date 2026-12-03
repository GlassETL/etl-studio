<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { api, type ApiError } from "@/api/client";

const props = defineProps<{ workflowId: string; nodeId: string; port?: string }>();

type PreviewJob = {
  id: string;
  status: string;
  mode: string;
  mode_label: string;
  warning: string;
  rows: Record<string, unknown>[];
  schema?: { columns?: { name: string; type?: string }[] } | unknown;
  row_count?: number | null;
  truncated?: boolean;
  offset?: number;
  limit?: number;
  error?: string | null;
  pagination_note?: string;
};

const mode = ref<"sample" | "full">("sample");
const job = ref<PreviewJob | null>(null);
const error = ref("");
const loading = ref(false);
const offset = ref(0);
const pageSize = 50;
let timer: number | undefined;

const columns = computed(() => {
  const rows = job.value?.rows ?? [];
  const sch = job.value?.schema as { columns?: { name: string }[] } | undefined;
  if (sch?.columns?.length) return sch.columns.map((c) => c.name);
  if (rows[0]) return Object.keys(rows[0]);
  return [];
});

function cell(v: unknown): string {
  if (v === null || v === undefined) return "NULL";
  return String(v);
}

async function refresh(id: string, off = offset.value): Promise<void> {
  const q = `?offset=${off}&limit=${pageSize}`;
  job.value = await api<PreviewJob>(`/api/v1/previews/${id}${q}`);
  if (job.value.status === "queued" || job.value.status === "running") {
    timer = window.setTimeout(() => refresh(id, off), 200);
  } else {
    loading.value = false;
  }
}

async function start(): Promise<void> {
  error.value = "";
  loading.value = true;
  offset.value = 0;
  if (timer) window.clearTimeout(timer);
  try {
    const created = await api<PreviewJob>(`/api/v1/workflows/${props.workflowId}/preview`, {
      method: "POST",
      body: JSON.stringify({ node_id: props.nodeId, port: props.port || "out", mode: mode.value }),
    });
    job.value = created;
    await refresh(created.id, 0);
  } catch (e) {
    loading.value = false;
    error.value = (e as ApiError).message ?? "预览失败";
  }
}

async function cancel(): Promise<void> {
  if (!job.value) return;
  try {
    job.value = await api<PreviewJob>(`/api/v1/previews/${job.value.id}/cancel`, { method: "POST" });
    loading.value = false;
  } catch (e) {
    error.value = (e as ApiError).message ?? "取消失败";
  }
}

async function turnPage(delta: number): Promise<void> {
  if (!job.value) return;
  const next = Math.max(0, offset.value + delta);
  offset.value = next;
  await refresh(job.value.id, next);
}

watch(
  () => props.nodeId,
  () => {
    job.value = null;
    error.value = "";
  },
);
</script>

<template>
  <section class="preview" data-testid="preview-panel">
    <header class="bar">
      <strong>预览</strong>
      <el-radio-group v-model="mode" data-testid="preview-mode">
        <el-radio-button value="sample">样例预览</el-radio-button>
        <el-radio-button value="full">完整预览</el-radio-button>
      </el-radio-group>
      <el-button type="primary" :disabled="!nodeId" :loading="loading" data-testid="preview-start" @click="start">开始预览</el-button>
      <el-button :disabled="!job || (job.status !== 'queued' && job.status !== 'running')" data-testid="preview-cancel" @click="cancel">取消</el-button>
    </header>
    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" data-testid="preview-error" />
    <el-alert v-if="job?.warning" :title="job.mode_label + '：' + job.warning" :type="job.mode === 'sample' ? 'warning' : 'info'" show-icon :closable="false" data-testid="preview-warning" />
    <el-alert v-if="job?.error" :title="job.error" type="error" show-icon :closable="false" />
    <p v-if="job" class="meta" data-testid="preview-status">
      状态 {{ job.status }} · 节点 {{ nodeId }} · 已返回 {{ job.rows?.length ?? 0 }} 行
      <span v-if="job.row_count != null">（快照共 {{ job.row_count }} 行）</span>
      <span v-if="job.truncated">，已截断</span>
    </p>
    <p v-if="job?.pagination_note" class="hint">{{ job.pagination_note }}</p>
    <el-table v-if="job && columns.length" :data="job.rows" size="small" border height="240" data-testid="preview-table">
      <el-table-column v-for="col in columns" :key="col" :prop="col" :label="col" min-width="120">
        <template #default="{ row }">{{ cell(row[col]) }}</template>
      </el-table-column>
    </el-table>
    <div v-if="job && job.status === 'succeeded'" class="pager">
      <el-button size="small" :disabled="offset <= 0" data-testid="preview-prev" @click="turnPage(-pageSize)">上一页</el-button>
      <el-button size="small" :disabled="(job.rows?.length ?? 0) < pageSize" data-testid="preview-next" @click="turnPage(pageSize)">下一页</el-button>
    </div>
  </section>
</template>

<style scoped>
.preview { border-top: 1px solid #ebeef5; padding: 8px 12px; background: #fafafa; }
.bar { display: flex; gap: 8px; align-items: center; margin-bottom: 8px; }
.meta, .hint { color: #606266; font-size: 12px; margin: 4px 0; }
.pager { margin-top: 8px; }
</style>
