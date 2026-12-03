<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
import { api, type ApiError } from "@/api/client";
import { useSessionStore } from "@/stores/session";

type Field = { name: string; label_zh: string; widget: string; example?: string; required?: boolean };
type DSType = { type: string; title_zh: string; category: string; needs_file?: boolean; needs_connection?: boolean; connection_type?: string; fields: Field[]; description_zh: string };
type FileItem = { path: string };
type Connection = { id: string; name: string; type: string };
type Dataset = { id: string; name: string; type: string; current_version_id?: string | null };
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
type Version = {
  id: string;
  version: number;
  status: string;
  protected?: boolean;
  error?: string | null;
  source_run_id?: string | null;
  source_node_id?: string | null;
  source_port?: string | null;
  row_count?: number | null;
};
type RunItem = { id: string; status: string; workflow_id?: string; created_at?: string };
type Artifact = { node_id: string; port: string; state: string; state_label?: string };
type Workflow = { id: string; name: string };
type Binding = { id: string; workflow_id: string; dataset_id: string; mode: string; fixed_version_id?: string | null; last_resolved_version_id?: string | null };
type PruneItem = { path: string; run_id?: string; protected?: boolean; reason?: string };

const session = useSessionStore();
const types = ref<DSType[]>([]);
const files = ref<FileItem[]>([]);
const connections = ref<Connection[]>([]);
const items = ref<Dataset[]>([]);
const workflows = ref<Workflow[]>([]);
const runs = ref<RunItem[]>([]);
const error = ref("");
const hint = ref("");
const dialog = ref(false);
const publishDialog = ref(false);
const saving = ref(false);
const publishing = ref(false);
const loadingPreview = ref(false);
const form = reactive({ name: "", type: "file.csv", path: "", connection_id: "", table: "", database: "", collection: "", app_token: "", table_id: "", spreadsheet_token: "", sheet_id: "", sheet: "" });
const publishForm = reactive({ run_id: "", node_port: "" });
const bindForm = reactive({ workflow_id: "", mode: "latest", fixed_version_id: "" });
const preview = ref<Preview | null>(null);
const activeId = ref("");
const versions = ref<Version[]>([]);
const currentVersionId = ref<string | null>(null);
const previewVersionId = ref("");
const artifacts = ref<Artifact[]>([]);
const bindings = ref<Binding[]>([]);
const prunePlan = ref<{ id: string; candidates: PruneItem[]; skipped: PruneItem[] } | null>(null);
const pruneResult = ref("");
const pruning = ref(false);

const currentType = computed(() => types.value.find((t) => t.type === form.type));
const typeTitle = (t: string) => types.value.find((x) => x.type === t)?.title_zh ?? t;
const fileChoices = computed(() => files.value.map((f) => f.path));
const connChoices = computed(() => {
  const want = currentType.value?.connection_type;
  return connections.value.filter((c) => !want || c.type === want);
});
const previewColumns = computed(() => preview.value?.schema?.fields ?? []);
const active = computed(() => items.value.find((d) => d.id === activeId.value) ?? null);
const isPublishedType = computed(() => active.value?.type === "etl.published");
const succeededRuns = computed(() => runs.value.filter((r) => r.status === "succeeded"));
const publishArtifacts = computed(() => artifacts.value.filter((a) => a.state === "available" || a.state === "partial" || !a.state));

function statusLabel(st: string): string {
  return ({ staging: "暂存中", published: "已发布", failed: "发布失败", latest: "始终使用最新已发布版本", fixed: "固定版本" } as Record<string, string>)[st] || st;
}

async function loadAll(): Promise<void> {
  if (!session.currentProjectId) return;
  error.value = "";
  const [t, f, c, d, w, r] = await Promise.all([
    api<{ items: DSType[] }>("/api/v1/dataset-types"),
    api<{ items: FileItem[] }>(`/api/v1/projects/${session.currentProjectId}/files`),
    api<{ items: Connection[] }>(`/api/v1/projects/${session.currentProjectId}/connections`),
    api<{ items: Dataset[] }>(`/api/v1/projects/${session.currentProjectId}/datasets`),
    api<{ items: Workflow[] }>(`/api/v1/projects/${session.currentProjectId}/workflows`),
    api<{ items: RunItem[] }>(`/api/v1/projects/${session.currentProjectId}/runs`),
  ]);
  types.value = t.items ?? [];
  files.value = f.items ?? [];
  connections.value = c.items ?? [];
  items.value = d.items ?? [];
  workflows.value = w.items ?? [];
  runs.value = r.items ?? [];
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
    await selectDataset(created.id);
  } catch (e) {
    error.value = (e as ApiError).message ?? "创建失败";
  } finally {
    saving.value = false;
  }
}

async function loadVersions(id: string): Promise<void> {
  const data = await api<{ items: Version[]; current_version_id?: string | null }>(`/api/v1/datasets/${id}/versions`);
  versions.value = data.items ?? [];
  currentVersionId.value = data.current_version_id ?? null;
  if (!previewVersionId.value || !versions.value.some((v) => v.id === previewVersionId.value)) {
    previewVersionId.value = currentVersionId.value ?? "";
  }
}

async function loadBindings(): Promise<void> {
  bindings.value = [];
  const lists = await Promise.all(
    workflows.value.map((w) => api<{ items: Binding[] }>(`/api/v1/workflows/${w.id}/bindings`).catch(() => ({ items: [] as Binding[] }))),
  );
  const wanted = activeId.value;
  bindings.value = lists.flatMap((l) => (l.items ?? []).filter((b) => b.dataset_id === wanted));
}

async function selectDataset(id: string): Promise<void> {
  activeId.value = id;
  preview.value = null;
  versions.value = [];
  bindings.value = [];
  prunePlan.value = null;
  pruneResult.value = "";
  error.value = "";
  hint.value = "";
  const ds = items.value.find((d) => d.id === id);
  if (ds?.type === "etl.published") {
    try {
      await loadVersions(id);
      await loadBindings();
    } catch (e) {
      error.value = (e as ApiError).message ?? "读取版本失败";
    }
    if (currentVersionId.value) {
      await openPreview(id, currentVersionId.value);
    } else {
      hint.value = "还没有已发布版本。请从一次成功运行中发布，失败不会影响尚不存在或仍在使用的旧版本。";
    }
    return;
  }
  await openPreview(id);
}

async function openPreview(id: string, versionId?: string): Promise<void> {
  activeId.value = id;
  preview.value = null;
  loadingPreview.value = true;
  error.value = "";
  try {
    const body: Record<string, unknown> = { limit: 50 };
    if (versionId) body.version_id = versionId;
    preview.value = await api<Preview>(`/api/v1/datasets/${id}/preview`, {
      method: "POST",
      body: JSON.stringify(body),
    });
    if (versionId) previewVersionId.value = versionId;
  } catch (e) {
    error.value = (e as ApiError).message ?? "预览失败";
    preview.value = null;
  } finally {
    loadingPreview.value = false;
  }
}

async function onPublishRunChange(runId: string): Promise<void> {
  publishForm.run_id = runId;
  publishForm.node_port = "";
  artifacts.value = [];
  if (!runId) return;
  const data = await api<{ items: Artifact[] }>(`/api/v1/runs/${runId}/artifacts`);
  artifacts.value = data.items ?? [];
  const first = publishArtifacts.value[0];
  if (first) publishForm.node_port = first.node_id + "::" + first.port;
}

function openPublish(): void {
  if (!active.value || active.value.type !== "etl.published") return;
  publishForm.run_id = "";
  publishForm.node_port = "";
  artifacts.value = [];
  error.value = "";
  hint.value = "";
  publishDialog.value = true;
  const last = succeededRuns.value[0];
  if (last) void onPublishRunChange(last.id);
}

async function publishVersion(): Promise<void> {
  if (!active.value) return;
  publishing.value = true;
  error.value = "";
  try {
    const [nodeId, port] = publishForm.node_port.split("::");
    await api(`/api/v1/datasets/${active.value.id}/publish`, {
      method: "POST",
      body: JSON.stringify({ run_id: publishForm.run_id, node_id: nodeId, port: port || "out" }),
    });
    publishDialog.value = false;
    await loadAll();
    await selectDataset(active.value.id);
    hint.value = "新版本已发布，当前可见指针已切换。";
  } catch (e) {
    error.value = (e as ApiError).message ?? "发布失败";
    try {
      if (active.value) await loadVersions(active.value.id);
    } catch {
      /* ignore */
    }
  } finally {
    publishing.value = false;
  }
}

async function saveBinding(): Promise<void> {
  error.value = "";
  hint.value = "";
  try {
    const body: Record<string, unknown> = { dataset_id: activeId.value, mode: bindForm.mode };
    if (bindForm.mode === "fixed") body.fixed_version_id = bindForm.fixed_version_id || currentVersionId.value;
    await api(`/api/v1/workflows/${bindForm.workflow_id}/bindings`, { method: "POST", body: JSON.stringify(body) });
    await loadBindings();
    hint.value = "已绑定。下游运行会记录当时实际解析到的版本。";
  } catch (e) {
    error.value = (e as ApiError).message ?? "绑定失败";
  }
}

async function resolveOne(id: string): Promise<void> {
  try {
    const res = await api<{ resolved_version_id: string; version: number }>(`/api/v1/bindings/${id}/resolve`, { method: "POST", body: "{}" });
    hint.value = `当前解析到 v${res.version}`;
    await loadBindings();
  } catch (e) {
    error.value = (e as ApiError).message ?? "解析失败";
  }
}

async function makePrunePlan(): Promise<void> {
  error.value = "";
  pruneResult.value = "";
  pruning.value = true;
  prunePlan.value = { id: "", candidates: [], skipped: [] };
  try {
    const data = await api<{ id: string; candidates?: PruneItem[]; skipped?: PruneItem[] }>(`/api/v1/projects/${session.currentProjectId}/artifacts/prune/plan`, { method: "POST", body: "{}" });
    prunePlan.value = { id: data.id, candidates: data.candidates ?? [], skipped: data.skipped ?? [] };
  } catch (e) {
    error.value = (e as ApiError).message ?? "生成清理计划失败";
    prunePlan.value = null;
  } finally {
    pruning.value = false;
  }
}

async function applyPrune(): Promise<void> {
  if (!prunePlan.value) return;
  error.value = "";
  try {
    const res = await api<{ message: string; deleted: string[]; refused: string[] }>(`/api/v1/projects/${session.currentProjectId}/artifacts/prune`, {
      method: "POST",
      body: JSON.stringify({ plan_id: prunePlan.value.id }),
    });
    const msg = (res.message || "已发布数据不会被删除") + `（删除 ${res.deleted?.length ?? 0} 个，拒绝 ${res.refused?.length ?? 0} 个）`;
    const id = activeId.value;
    if (id) await selectDataset(id);
    pruneResult.value = msg;
  } catch (e) {
    error.value = (e as ApiError).message ?? "执行清理失败";
  }
}

function cell(v: unknown): string {
  if (v === null || v === undefined) return "（空）";
  if (typeof v === "object") return JSON.stringify(v);
  return String(v);
}

function workflowName(id: string): string {
  return workflows.value.find((w) => w.id === id)?.name ?? id;
}

onMounted(loadAll);
watch(() => session.currentProjectId, loadAll);
</script>

<template>
  <main class="page" data-testid="datasets-page">
    <h2>数据集</h2>
    <p class="hint">选择已上传的文件、已测试成功的数据连接，或把一次成功运行的结果发布为版本化数据集。默认不必编写 SQL。保存草稿、发布工作流、执行和发布数据集是四个独立动作；发布失败时仍使用旧版本。</p>
    <el-button type="primary" data-testid="new-dataset" @click="openCreate">新建数据集</el-button>
    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" class="gap" data-testid="dataset-error" />
    <el-alert v-if="hint" :title="hint" type="info" show-icon :closable="true" class="gap" data-testid="dataset-hint" />
    <el-table :data="items" class="gap" empty-text="还没有数据集。" highlight-current-row @row-click="(row: Dataset) => selectDataset(row.id)">
      <el-table-column prop="name" label="名称" />
      <el-table-column label="类型" width="180">
        <template #default="{ row }">{{ typeTitle(row.type) }}</template>
      </el-table-column>
      <el-table-column label="当前版本" width="160">
        <template #default="{ row }">{{ row.type === "etl.published" ? (row.current_version_id ? "已发布" : "尚未发布") : "—" }}</template>
      </el-table-column>
      <el-table-column label="操作" width="140">
        <template #default="{ row }">
          <el-button size="small" data-testid="preview-dataset" @click.stop="selectDataset(row.id)">打开</el-button>
        </template>
      </el-table-column>
    </el-table>

    <section v-if="isPublishedType" class="gap" data-testid="publish-panel">
      <h3>已发布版本</h3>
      <p class="hint">可见版本在发布校验成功后才会切换。失败的暂存版本会保留记录，但不会替换当前指针。</p>
      <el-button type="primary" data-testid="open-publish" @click="openPublish">发布新版本</el-button>
      <el-table :data="versions" size="small" class="gap" data-testid="version-table">
        <el-table-column label="版本" width="90">
          <template #default="{ row }">v{{ row.version }}</template>
        </el-table-column>
        <el-table-column label="状态" width="120">
          <template #default="{ row }">{{ statusLabel(row.status) }}</template>
        </el-table-column>
        <el-table-column label="当前" width="80">
          <template #default="{ row }">{{ row.id === currentVersionId ? "是" : "" }}</template>
        </el-table-column>
        <el-table-column label="保护" width="80">
          <template #default="{ row }">{{ row.protected ? "是" : "" }}</template>
        </el-table-column>
        <el-table-column label="来源节点">
          <template #default="{ row }">{{ row.source_node_id }} / {{ row.source_port }}</template>
        </el-table-column>
        <el-table-column prop="error" label="说明" />
        <el-table-column label="操作" width="100">
          <template #default="{ row }">
            <el-button v-if="row.status === 'published'" size="small" data-testid="preview-version" @click="openPreview(activeId, row.id)">预览此版本</el-button>
          </template>
        </el-table-column>
      </el-table>

      <h3>下游绑定</h3>
      <p class="hint">定时或手动运行时，可固定某一版本，或在运行时解析最新已发布版本，并记录实际解析结果。</p>
      <div class="bar">
        <div data-testid="bind-workflow">
          <el-select v-model="bindForm.workflow_id" placeholder="选择下游工作流" style="width: 220px">
            <el-option v-for="w in workflows" :key="w.id" :label="w.name" :value="w.id" />
          </el-select>
        </div>
        <div data-testid="bind-mode">
          <el-select v-model="bindForm.mode" placeholder="绑定方式" style="width: 220px">
            <el-option label="始终使用最新已发布版本" value="latest" />
            <el-option label="固定版本" value="fixed" />
          </el-select>
        </div>
        <div v-if="bindForm.mode === 'fixed'" data-testid="bind-version">
          <el-select v-model="bindForm.fixed_version_id" placeholder="选择版本" style="width: 160px">
            <el-option v-for="v in versions.filter((x) => x.status === 'published')" :key="v.id" :label="'v' + v.version" :value="v.id" />
          </el-select>
        </div>
        <el-button data-testid="save-binding" type="primary" :disabled="!bindForm.workflow_id" @click="saveBinding">保存绑定</el-button>
      </div>
      <el-table :data="bindings" size="small" class="gap" data-testid="binding-table">
        <el-table-column label="工作流">
          <template #default="{ row }">{{ workflowName(row.workflow_id) }}</template>
        </el-table-column>
        <el-table-column label="方式">
          <template #default="{ row }">{{ statusLabel(row.mode) }}</template>
        </el-table-column>
        <el-table-column prop="last_resolved_version_id" label="最近解析版本" />
        <el-table-column label="操作" width="120">
          <template #default="{ row }">
            <el-button size="small" data-testid="resolve-binding" @click="resolveOne(row.id)">立即解析</el-button>
          </template>
        </el-table-column>
      </el-table>

      <h3>清理计划</h3>
      <p class="hint">清理不会删除已发布副本或仍被引用、已锁定的产物。</p>
      <el-button data-testid="prune-plan" @click="makePrunePlan">预览清理计划</el-button>
      <el-button data-testid="prune-apply" :disabled="!prunePlan || !prunePlan.id || pruning" @click="applyPrune">执行清理</el-button>
      <p v-if="pruneResult" class="hint" data-testid="prune-result">{{ pruneResult }}</p>
      <div v-if="prunePlan" data-testid="prune-plan-panel" class="gap">
        <p v-if="pruning" class="hint">正在生成清理计划…</p>
        <p v-else class="hint">将删除 {{ prunePlan.candidates?.length ?? 0 }} 个，跳过 {{ prunePlan.skipped?.length ?? 0 }} 个受保护项。已发布数据不会被删除。</p>
        <el-table :data="(prunePlan.skipped ?? []).slice(0, 50)" size="small" data-testid="prune-skipped">
          <el-table-column prop="path" label="受保护路径" />
          <el-table-column prop="reason" label="原因" />
        </el-table>
      </div>
    </section>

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
          <div data-testid="dataset-type">
            <el-select v-model="form.type" style="width: 100%">
              <el-option v-for="t in types" :key="t.type" :label="t.title_zh" :value="t.type" />
            </el-select>
          </div>
          <p class="help">{{ currentType?.description_zh }}</p>
        </el-form-item>
        <el-form-item v-if="currentType?.needs_file" label="选择文件" required>
          <div data-testid="dataset-file">
            <el-select v-model="form.path" style="width: 100%" placeholder="请先在「文件」中上传">
              <el-option v-for="p in fileChoices" :key="p" :label="p" :value="p" />
            </el-select>
          </div>
        </el-form-item>
        <el-form-item v-if="form.type === 'file.excel'" label="工作表（可选）">
          <el-input v-model="form.sheet" placeholder="Sheet1" />
        </el-form-item>
        <el-form-item v-if="currentType?.needs_connection" label="数据连接" required>
          <div data-testid="dataset-connection">
            <el-select v-model="form.connection_id" style="width: 100%">
              <el-option v-for="c in connChoices" :key="c.id" :label="c.name" :value="c.id" />
            </el-select>
          </div>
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

    <el-dialog v-model="publishDialog" title="发布新版本" width="560px">
      <p class="help">从一次成功运行中选择节点产物。系统会先写入暂存目录并校验，成功后再切换可见版本；失败时旧版本仍然可用。</p>
      <el-form label-position="top">
        <el-form-item label="来源运行" required>
          <div data-testid="publish-run">
            <el-select v-model="publishForm.run_id" style="width: 100%" placeholder="选择已成功的运行" @change="onPublishRunChange">
              <el-option v-for="r in succeededRuns" :key="r.id" :label="r.id + '（成功）'" :value="r.id" />
            </el-select>
          </div>
        </el-form-item>
        <el-form-item label="节点与端口" required>
          <div data-testid="publish-artifact">
            <el-select v-model="publishForm.node_port" style="width: 100%" placeholder="选择产物">
              <el-option v-for="a in publishArtifacts" :key="a.node_id + '::' + a.port" :label="a.node_id + ' / ' + a.port + (a.state_label ? ' · ' + a.state_label : '')" :value="a.node_id + '::' + a.port" />
            </el-select>
          </div>
        </el-form-item>
      </el-form>
      <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" />
      <template #footer>
        <el-button @click="publishDialog = false">取消</el-button>
        <el-button type="primary" :loading="publishing" :disabled="!publishForm.run_id || !publishForm.node_port" data-testid="publish-submit" @click="publishVersion">发布</el-button>
      </template>
    </el-dialog>
  </main>
</template>

<style scoped>
.page { padding: 24px; }
.hint, .help { color: #606266; }
.gap { margin-top: 12px; }
.bar { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin-top: 8px; }
</style>
