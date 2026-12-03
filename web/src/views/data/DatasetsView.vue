<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
import { api, type ApiError } from "@/api/client";
import { useSessionStore } from "@/stores/session";

type Field = { name: string; label_zh: string; widget: string; example?: string; required?: boolean };
type DSType = { type: string; title_zh: string; category: string; needs_file?: boolean; needs_connection?: boolean; connection_type?: string; fields: Field[]; description_zh: string };
type FileItem = { path: string };
type Connection = { id: string; name: string; type: string };
type Dataset = { id: string; name: string; type: string };
type Preview = {
  schema?: { fields?: { name: string; type: string; nullable?: boolean }[] };
  rows?: Record<string, unknown>[];
  truncated?: boolean;
  limit?: number;
  source?: string;
  mode?: string;
  message?: string;
  row_count?: number | null;
};

const session = useSessionStore();
const types = ref<DSType[]>([]);
const files = ref<FileItem[]>([]);
const connections = ref<Connection[]>([]);
const items = ref<Dataset[]>([]);
const error = ref("");
const dialog = ref(false);
const saving = ref(false);
const loadingPreview = ref(false);
const form = reactive({ name: "", type: "file.csv", path: "", connection_id: "", table: "", database: "", collection: "", app_token: "", table_id: "", spreadsheet_token: "", sheet_id: "", sheet: "" });
const preview = ref<Preview | null>(null);
const activeId = ref("");

const currentType = computed(() => types.value.find((t) => t.type === form.type));
const typeTitle = (t: string) => types.value.find((x) => x.type === t)?.title_zh ?? t;
const fileChoices = computed(() => files.value.map((f) => f.path));
const connChoices = computed(() => {
  const want = currentType.value?.connection_type;
  return connections.value.filter((c) => !want || c.type === want);
});
const previewColumns = computed(() => preview.value?.schema?.fields ?? []);

async function loadAll(): Promise<void> {
  if (!session.currentProjectId) return;
  error.value = "";
  const [t, f, c, d] = await Promise.all([
    api<{ items: DSType[] }>("/api/v1/dataset-types"),
    api<{ items: FileItem[] }>(`/api/v1/projects/${session.currentProjectId}/files`),
    api<{ items: Connection[] }>(`/api/v1/projects/${session.currentProjectId}/connections`),
    api<{ items: Dataset[] }>(`/api/v1/projects/${session.currentProjectId}/datasets`),
  ]);
  types.value = t.items ?? [];
  files.value = f.items ?? [];
  connections.value = c.items ?? [];
  items.value = d.items ?? [];
}

function openCreate(): void {
  form.name = "";
  form.type = "file.csv";
  form.path = files.value[0]?.path ?? "";
  form.connection_id = "";
  form.table = form.database = form.collection = form.app_token = form.table_id = form.spreadsheet_token = form.sheet_id = form.sheet = "";
  dialog.value = true;
  error.value = "";
}

function resourceSpec(): Record<string, string> {
  const t = form.type;
  if (t.startsWith("file.")) {
    const spec: Record<string, string> = { path: form.path };
    if (form.sheet) spec.sheet = form.sheet;
    return spec;
  }
  if (t === "mysql.table") return { table: form.table, database: form.database };
  if (t === "mongodb.collection") return { collection: form.collection, database: form.database };
  if (t === "feishu.bitable") return { app_token: form.app_token, table_id: form.table_id };
  if (t === "feishu.sheet") return { spreadsheet_token: form.spreadsheet_token, sheet_id: form.sheet_id };
  return {};
}

async function save(): Promise<void> {
  saving.value = true;
  error.value = "";
  try {
    const body: Record<string, unknown> = { name: form.name, type: form.type, resource_spec: resourceSpec() };
    if (currentType.value?.needs_connection) body.connection_id = form.connection_id;
    const created = await api<Dataset>(`/api/v1/projects/${session.currentProjectId}/datasets`, {
      method: "POST",
      body: JSON.stringify(body),
    });
    dialog.value = false;
    await loadAll();
    await openPreview(created.id);
  } catch (e) {
    error.value = (e as ApiError).message ?? "创建失败";
  } finally {
    saving.value = false;
  }
}

async function openPreview(id: string): Promise<void> {
  activeId.value = id;
  preview.value = null;
  loadingPreview.value = true;
  error.value = "";
  try {
    preview.value = await api<Preview>(`/api/v1/datasets/${id}/preview`, {
      method: "POST",
      body: JSON.stringify({ limit: 50 }),
    });
  } catch (e) {
    error.value = (e as ApiError).message ?? "预览失败";
    preview.value = null;
  } finally {
    loadingPreview.value = false;
  }
}

function cell(v: unknown): string {
  if (v === null || v === undefined) return "（空）";
  if (typeof v === "object") return JSON.stringify(v);
  return String(v);
}

onMounted(loadAll);
watch(() => session.currentProjectId, loadAll);
</script>

<template>
  <main class="page" data-testid="datasets-page">
    <h2>数据集</h2>
    <p class="hint">选择已上传的文件，或已测试成功的数据连接，即可查看字段和预览数据。默认不必编写 SQL。</p>
    <el-button type="primary" data-testid="new-dataset" @click="openCreate">新建数据集</el-button>
    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" class="gap" data-testid="dataset-error" />
    <el-table :data="items" class="gap" empty-text="还没有数据集。" highlight-current-row @row-click="(row: Dataset) => openPreview(row.id)">
      <el-table-column prop="name" label="名称" />
      <el-table-column label="类型" width="180">
        <template #default="{ row }">{{ typeTitle(row.type) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="120">
        <template #default="{ row }">
          <el-button size="small" data-testid="preview-dataset" @click.stop="openPreview(row.id)">预览</el-button>
        </template>
      </el-table-column>
    </el-table>

    <section v-if="loadingPreview" class="gap">正在读取真实数据预览…</section>
    <section v-else-if="preview" class="gap" data-testid="preview-panel">
      <h3>字段与预览</h3>
      <p class="hint">来源：{{ preview.source }}；模式：{{ preview.mode }}；最多 {{ preview.limit }} 行{{ preview.truncated ? "（已截断）" : "" }}。</p>
      <el-table :data="previewColumns" size="small" class="gap" data-testid="schema-table">
        <el-table-column prop="name" label="字段名" />
        <el-table-column prop="type" label="类型" />
      </el-table>
      <el-table :data="preview.rows ?? []" size="small" class="gap" data-testid="preview-table">
        <el-table-column v-for="col in previewColumns" :key="col.name" :label="col.name">
          <template #default="{ row }">{{ cell(row[col.name]) }}</template>
        </el-table-column>
      </el-table>
    </section>

    <el-dialog v-model="dialog" title="新建数据集" width="560px">
      <el-form label-position="top">
        <el-form-item label="数据集名称" required>
          <el-input v-model="form.name" data-testid="dataset-name" />
        </el-form-item>
        <el-form-item label="类型" required>
          <el-select v-model="form.type" data-testid="dataset-type" style="width: 100%">
            <el-option v-for="t in types" :key="t.type" :label="t.title_zh" :value="t.type" />
          </el-select>
          <p class="help">{{ currentType?.description_zh }}</p>
        </el-form-item>
        <el-form-item v-if="currentType?.needs_file" label="选择文件" required>
          <el-select v-model="form.path" data-testid="dataset-file" style="width: 100%" placeholder="请先在「文件」中上传">
            <el-option v-for="p in fileChoices" :key="p" :label="p" :value="p" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="form.type === 'file.excel'" label="工作表（可选）">
          <el-input v-model="form.sheet" placeholder="Sheet1" />
        </el-form-item>
        <el-form-item v-if="currentType?.needs_connection" label="数据连接" required>
          <el-select v-model="form.connection_id" data-testid="dataset-connection" style="width: 100%">
            <el-option v-for="c in connChoices" :key="c.id" :label="c.name" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="form.type === 'mysql.table'" label="数据库（可选）">
          <el-input v-model="form.database" placeholder="默认使用连接中的数据库" />
        </el-form-item>
        <el-form-item v-if="form.type === 'mysql.table'" label="数据表" required>
          <el-input v-model="form.table" data-testid="dataset-table" placeholder="例如 orders" />
        </el-form-item>
        <el-form-item v-if="form.type === 'mongodb.collection'" label="集合" required>
          <el-input v-model="form.collection" />
        </el-form-item>
        <template v-if="form.type === 'feishu.bitable'">
          <el-form-item label="多维表格 App Token" required><el-input v-model="form.app_token" /></el-form-item>
          <el-form-item label="数据表 ID" required><el-input v-model="form.table_id" /></el-form-item>
        </template>
        <template v-if="form.type === 'feishu.sheet'">
          <el-form-item label="电子表格 Token" required><el-input v-model="form.spreadsheet_token" /></el-form-item>
          <el-form-item label="工作表 ID（可选）"><el-input v-model="form.sheet_id" /></el-form-item>
        </template>
      </el-form>
      <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" />
      <template #footer>
        <el-button @click="dialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" data-testid="dataset-save" @click="save">创建并预览</el-button>
      </template>
    </el-dialog>
  </main>
</template>

<style scoped>
.page { padding: 24px; }
.hint, .help { color: #606266; }
.gap { margin-top: 12px; }
</style>
