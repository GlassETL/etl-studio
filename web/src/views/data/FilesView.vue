<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { api, fileToBase64, type ApiError } from "@/api/client";
import { useSessionStore } from "@/stores/session";

type FileItem = { path: string; size: number; updated_at: string };

const session = useSessionStore();
const items = ref<FileItem[]>([]);
const error = ref("");
const uploading = ref(false);
const input = ref<HTMLInputElement | null>(null);

async function load(): Promise<void> {
  if (!session.currentProjectId) return;
  error.value = "";
  try {
    const res = await api<{ items: FileItem[] }>(`/api/v1/projects/${session.currentProjectId}/files`);
    items.value = res.items ?? [];
  } catch (e) {
    error.value = (e as ApiError).message;
  }
}

async function onPick(ev: Event): Promise<void> {
  const files = (ev.target as HTMLInputElement).files;
  if (!files?.length || !session.currentProjectId) return;
  uploading.value = true;
  error.value = "";
  try {
    for (const file of Array.from(files)) {
      const content = await fileToBase64(file);
      const path = "data/" + file.name.replace(/^.*[/\\]/, "");
      await api(`/api/v1/projects/${session.currentProjectId}/files`, {
        method: "POST",
        body: JSON.stringify({ path, content, encoding: "base64" }),
      });
    }
    await load();
  } catch (e) {
    error.value = (e as ApiError).message ?? "上传失败";
  } finally {
    uploading.value = false;
    if (input.value) input.value.value = "";
  }
}

onMounted(load);
watch(() => session.currentProjectId, load);
</script>

<template>
  <main class="page" data-testid="files-page">
    <h2>文件</h2>
    <p class="hint">上传 CSV、Excel、Parquet 或 JSON 文件。上传后可在「数据集」中选择并预览，不必手写路径。</p>
    <input ref="input" class="hidden" type="file" multiple data-testid="file-input" @change="onPick" />
    <el-button type="primary" :loading="uploading" data-testid="upload-btn" @click="input?.click()">上传文件</el-button>
    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" class="gap" />
    <el-table :data="items" class="gap" empty-text="还没有文件，请先上传。" data-testid="files-table">
      <el-table-column prop="path" label="路径" />
      <el-table-column prop="size" label="大小（字节）" width="140" />
      <el-table-column prop="updated_at" label="更新时间" width="220" />
    </el-table>
  </main>
</template>

<style scoped>
.page { padding: 24px; }
.hint { color: #606266; }
.gap { margin-top: 12px; }
.hidden { display: none; }
</style>
