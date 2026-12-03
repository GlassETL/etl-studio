<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { api, type ApiError } from "@/api/client";
import { useSessionStore } from "@/stores/session";

type WF = { id: string; name: string; draft_revision: number; published_version_id?: string | null };

const session = useSessionStore();
const router = useRouter();
const items = ref<WF[]>([]);
const error = ref("");
const name = ref("");

async function load(): Promise<void> {
  if (!session.currentProjectId) return;
  const res = await api<{ items: WF[] }>(`/api/v1/projects/${session.currentProjectId}/workflows`);
  items.value = res.items ?? [];
}

async function create(): Promise<void> {
  error.value = "";
  if (!name.value.trim()) {
    error.value = "请填写工作流名称";
    return;
  }
  try {
    const wf = await api<WF>(`/api/v1/projects/${session.currentProjectId}/workflows`, {
      method: "POST",
      body: JSON.stringify({ name: name.value.trim() }),
    });
    await router.push(`/workflows/${wf.id}`);
  } catch (e) {
    error.value = (e as ApiError).message ?? "创建失败";
  }
}

onMounted(load);
watch(() => session.currentProjectId, load);
</script>

<template>
  <main class="page" data-testid="workflow-list">
    <h2>数据加工</h2>
    <p class="hint">创建工作流后，在画布上拖拽节点、连接端口并保存。默认不必编写 JSON 或 SQL。</p>
    <div class="row">
      <el-input v-model="name" placeholder="工作流名称，例如：销量汇总" data-testid="wf-name" style="width: 280px" />
      <el-button type="primary" data-testid="wf-create" @click="create">新建工作流</el-button>
    </div>
    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" class="gap" />
    <el-table :data="items" class="gap" empty-text="还没有工作流。" @row-click="(row: WF) => router.push('/workflows/' + row.id)">
      <el-table-column prop="name" label="名称" />
      <el-table-column prop="draft_revision" label="草稿修订" width="120" />
      <el-table-column label="操作" width="140">
        <template #default="{ row }">
          <el-button size="small" data-testid="wf-open" @click.stop="router.push('/workflows/' + row.id)">打开画布</el-button>
        </template>
      </el-table-column>
    </el-table>
  </main>
</template>

<style scoped>
.page { padding: 24px; }
.hint { color: #606266; }
.row { display: flex; gap: 8px; }
.gap { margin-top: 12px; }
</style>
