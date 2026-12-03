<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { api, type ApiError } from "@/api/client";
import { useSessionStore } from "@/stores/session";

type Run = { id: string; status: string; error?: string | null; pinned?: boolean; created_at: string; workflow_id: string };

const session = useSessionStore();
const router = useRouter();
const items = ref<Run[]>([]);
const error = ref("");

async function load(): Promise<void> {
  error.value = "";
  if (!session.currentProjectId) return;
  try {
    const res = await api<{ items: Run[] }>(`/api/v1/projects/${session.currentProjectId}/runs`);
    items.value = res.items ?? [];
  } catch (e) {
    error.value = (e as ApiError).message ?? "列出运行失败";
  }
}

function label(st: string): string {
  return ({ succeeded: "成功", failed: "失败", canceled: "已取消", running: "运行中", queued: "排队", blocked: "阻塞" } as Record<string, string>)[st] || st;
}

onMounted(load);
watch(() => session.currentProjectId, load);
</script>

<template>
  <div class="page" data-testid="run-list">
    <h2>运行中心</h2>
    <p class="hint">查看每次执行的节点状态、产物和事件。失败与阻塞会如实显示，不会把断线当成失败。</p>
    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" />
    <el-table :data="items" stripe @row-click="(row: Run) => router.push('/runs/' + row.id)">
      <el-table-column prop="id" label="运行编号" min-width="220">
        <template #default="{ row }"><a :data-testid="'run-link-' + row.id" @click.prevent="router.push('/runs/' + row.id)">{{ row.id }}</a></template>
      </el-table-column>
      <el-table-column label="状态" width="120">
        <template #default="{ row }"><span :data-testid="'run-status-' + row.id">{{ label(row.status) }}</span></template>
      </el-table-column>
      <el-table-column label="锁定" width="80">
        <template #default="{ row }">{{ row.pinned ? "已锁定" : "—" }}</template>
      </el-table-column>
      <el-table-column prop="created_at" label="创建时间" width="200" />
    </el-table>
    <p v-if="!items.length" class="hint">还没有运行。请先在数据加工中发布并执行工作流。</p>
  </div>
</template>

<style scoped>
.page { padding: 16px 24px; }
.hint { color: #909399; }
a { color: #409eff; cursor: pointer; }
</style>
