<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { useRoute } from "vue-router";
import { api, getToken, type ApiError } from "@/api/client";

type Node = { node_id: string; type?: string | null; status: string; error?: string | null; row_count?: number | null };
type Artifact = { node_id: string; port: string; state: string; state_label?: string; state_note?: string; uri: string; row_count?: number | null };
type Run = { id: string; project_id: string; status: string; error?: string | null; pinned?: boolean; nodes?: Node[]; parent_run_id?: string | null };

const route = useRoute();
const runId = computed(() => String(route.params.id));
const run = ref<Run | null>(null);
const artifacts = ref<Artifact[]>([]);
const error = ref("");
const sseStatus = ref("未连接");
const events = ref<{ sequence: number; type?: string; status?: string; node_id?: string }[]>([]);
const publishOpen = ref(false);
const publishing = ref(false);
const publishName = ref("");
const publishTarget = ref("");
const publishArt = ref("");
const publishedSets = ref<{ id: string; name: string; type: string }[]>([]);
let stop = false;
let lastSeq = 0;
let timer: number | undefined;

function statusLabel(st: string): string {
  return ({ succeeded: "成功", failed: "失败", canceled: "已取消", running: "运行中", queued: "排队", blocked: "阻塞", skipped: "跳过" } as Record<string, string>)[st] || st;
}

async function load(): Promise<void> {
  try {
    run.value = await api<Run>(`/api/v1/runs/${runId.value}`);
    const arts = await api<{ items: Artifact[] }>(`/api/v1/runs/${runId.value}/artifacts`);
    artifacts.value = arts.items ?? [];
  } catch (e) {
    error.value = (e as ApiError).message ?? "读取运行失败";
  }
}

async function pin(on: boolean): Promise<void> {
  run.value = await api<Run>(`/api/v1/runs/${runId.value}/pin`, { method: on ? "POST" : "DELETE" });
}

async function cancel(): Promise<void> {
  run.value = await api<Run>(`/api/v1/runs/${runId.value}/cancel`, { method: "POST" });
}

async function openPublish(): Promise<void> {
  error.value = "";
  publishName.value = "运行结果发布";
  publishTarget.value = "";
  publishArt.value = artifacts.value[0] ? artifacts.value[0].node_id + "::" + artifacts.value[0].port : "";
  if (run.value) {
    const ds = await api<{ items: { id: string; name: string; type: string }[] }>(`/api/v1/projects/${run.value.project_id}/datasets`);
    publishedSets.value = (ds.items ?? []).filter((d) => d.type === "etl.published");
  }
  publishOpen.value = true;
}

async function publishFromRun(): Promise<void> {
  if (!run.value) return;
  publishing.value = true;
  error.value = "";
  try {
    let dsId = publishTarget.value;
    if (!dsId) {
      const created = await api<{ id: string }>(`/api/v1/projects/${run.value.project_id}/datasets`, {
        method: "POST",
        body: JSON.stringify({ name: publishName.value || "运行结果发布", type: "etl.published", resource_spec: {} }),
      });
      dsId = created.id;
    }
    const [nodeId, port] = publishArt.value.split("::");
    await api(`/api/v1/datasets/${dsId}/publish`, {
      method: "POST",
      body: JSON.stringify({ run_id: run.value.id, node_id: nodeId, port: port || "out" }),
    });
    publishOpen.value = false;
  } catch (e) {
    error.value = (e as ApiError).message ?? "发布失败";
  } finally {
    publishing.value = false;
  }
}

async function resume(): Promise<void> {
  error.value = "";
  const failed = run.value?.nodes?.find((n) => n.status === "failed");
  try {
    await api(`/api/v1/runs/${runId.value}/resume`, { method: "POST", body: JSON.stringify({ from_node: failed?.node_id || "unknown" }) });
  } catch (e) {
    error.value = (e as ApiError).message ?? "恢复失败";
  }
}

async function stream(): Promise<void> {
  while (!stop) {
    sseStatus.value = lastSeq ? "重连中" : "连接中";
    const headers: Record<string, string> = { Accept: "text/event-stream", Authorization: `Bearer ${getToken()}` };
    if (lastSeq > 0) headers["Last-Event-ID"] = String(lastSeq);
    try {
      const res = await fetch(`/api/v1/runs/${runId.value}/events`, { headers, credentials: "include" });
      if (!res.ok || !res.body) throw new Error("SSE 连接失败");
      sseStatus.value = "已连接";
      const reader = res.body.getReader();
      const dec = new TextDecoder();
      let buf = "";
      while (!stop) {
        const { done, value } = await reader.read();
        if (done) break;
        buf += dec.decode(value, { stream: true });
        const parts = buf.split("\n\n");
        buf = parts.pop() ?? "";
        for (const block of parts) {
          const idLine = block.split("\n").find((l) => l.startsWith("id:"));
          const dataLine = block.split("\n").find((l) => l.startsWith("data:"));
          if (idLine) {
            const seq = Number(idLine.slice(3).trim());
            if (seq > lastSeq) lastSeq = seq;
          }
          if (dataLine) {
            try {
              const ev = JSON.parse(dataLine.slice(5).trim()) as { sequence?: number; type?: string; status?: string; node_id?: string };
              if (ev.sequence && events.value.every((e) => e.sequence !== ev.sequence)) events.value.push({ sequence: ev.sequence, type: ev.type, status: ev.status, node_id: ev.node_id });
            } catch {
              /* heartbeat or done */
            }
          }
        }
      }
    } catch {
      if (stop) return;
      sseStatus.value = "重连中（已保留已收事件）";
      await new Promise((r) => setTimeout(r, 400));
    }
    if (!stop) await load();
  }
}

onMounted(() => {
  void load();
  void stream();
  timer = window.setInterval(() => {
    if (run.value && ["queued", "running"].includes(run.value.status)) void load();
  }, 1000);
});
onUnmounted(() => {
  stop = true;
  if (timer) window.clearInterval(timer);
});
</script>

<template>
  <div class="page" data-testid="run-detail" v-if="run">
    <h2>运行详情</h2>
    <p class="meta">编号 {{ run.id }} · 状态 <strong data-testid="run-status">{{ statusLabel(run.status) }}</strong> · 事件流 {{ sseStatus }}</p>
    <p v-if="run.parent_run_id" class="hint">由运行 {{ run.parent_run_id }} 恢复而来</p>
    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" data-testid="run-error" />
    <el-alert v-if="run.error" :title="run.error" type="error" show-icon :closable="false" />
    <div class="bar">
      <el-button data-testid="run-pin" @click="pin(!run.pinned)">{{ run.pinned ? "取消锁定" : "锁定产物" }}</el-button>
      <el-button data-testid="run-cancel" :disabled="run.status !== 'running' && run.status !== 'queued'" @click="cancel">取消</el-button>
      <el-button data-testid="run-resume" @click="resume">从失败节点恢复</el-button>
      <el-button data-testid="run-publish" :disabled="run.status !== 'succeeded'" @click="openPublish">发布为数据集</el-button>
    </div>
    <h3>节点状态</h3>
    <el-table :data="run.nodes ?? []" size="small" border data-testid="run-nodes">
      <el-table-column prop="node_id" label="节点" />
      <el-table-column prop="type" label="类型" />
      <el-table-column label="状态">
        <template #default="{ row }"><span :data-testid="'node-status-' + row.node_id">{{ statusLabel(row.status) }}</span></template>
      </el-table-column>
      <el-table-column prop="error" label="异常" />
    </el-table>
    <h3>产物</h3>
    <el-table :data="artifacts" size="small" border data-testid="run-artifacts">
      <el-table-column prop="node_id" label="节点" />
      <el-table-column prop="port" label="端口" width="100" />
      <el-table-column label="状态">
        <template #default="{ row }">{{ row.state_label || row.state }}</template>
      </el-table-column>
      <el-table-column label="说明">
        <template #default="{ row }"><span class="warn">{{ row.state_note }}</span></template>
      </el-table-column>
    </el-table>
    <p class="hint">断线会自动重连并使用 Last-Event-ID 续传，已收到的事件不会丢失。过期或归档失败的产物不会去实时源重查。</p>
    <el-dialog v-model="publishOpen" title="发布为数据集" width="520px">
      <p class="hint">保存草稿、发布工作流、执行和发布数据集是四个独立动作。发布先写入暂存，成功后再切换可见版本。</p>
      <el-form label-position="top">
        <el-form-item label="发布到已有数据集（可选）">
          <div data-testid="run-publish-target">
            <el-select v-model="publishTarget" clearable placeholder="新建一个发布结果数据集" style="width: 100%">
              <el-option v-for="d in publishedSets" :key="d.id" :label="d.name" :value="d.id" />
            </el-select>
          </div>
        </el-form-item>
        <el-form-item v-if="!publishTarget" label="新数据集名称" required>
          <el-input v-model="publishName" data-testid="run-publish-name" />
        </el-form-item>
        <el-form-item label="节点与端口" required>
          <div data-testid="run-publish-artifact">
            <el-select v-model="publishArt" style="width: 100%">
              <el-option v-for="a in artifacts" :key="a.node_id + '::' + a.port" :label="a.node_id + ' / ' + a.port" :value="a.node_id + '::' + a.port" />
            </el-select>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="publishOpen = false">取消</el-button>
        <el-button type="primary" :loading="publishing" data-testid="run-publish-submit" @click="publishFromRun">发布</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.page { padding: 16px 24px; }
.meta, .hint { color: #606266; }
.bar { margin: 12px 0; display: flex; gap: 8px; }
.warn { color: #c45656; }
</style>
