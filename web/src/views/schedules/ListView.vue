<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
import { api, type ApiError } from "@/api/client";
import { useSessionStore } from "@/stores/session";

type Workflow = { id: string; name: string };
type Dataset = { id: string; name: string };
type Dep = { depends_on_type: string; depends_on_id: string };
type Schedule = {
  id: string;
  name: string;
  workflow_id: string;
  cron_expr: string;
  timezone: string;
  enabled: boolean;
  misfire_policy: string;
  overlap_policy: string;
  concurrency_limit: number;
  timeout_seconds: number;
  next_run_at?: string | null;
  last_skip_reason?: string | null;
  dependencies?: Dep[];
};

const presets = [
  { label: "每分钟", value: "* * * * *" },
  { label: "每小时整点", value: "0 * * * *" },
  { label: "每天 08:00", value: "0 8 * * *" },
  { label: "工作日 09:00", value: "0 9 * * 1-5" },
];

const session = useSessionStore();
const items = ref<Schedule[]>([]);
const workflows = ref<Workflow[]>([]);
const datasets = ref<Dataset[]>([]);
const error = ref("");
const hint = ref("");
const dialog = ref(false);
const saving = ref(false);
const form = reactive({
  name: "",
  workflow_id: "",
  preset: "* * * * *",
  cron_expr: "* * * * *",
  custom: false,
  timezone: "Asia/Shanghai",
  misfire_policy: "skip",
  overlap_policy: "skip",
  concurrency_limit: 1,
  timeout_seconds: 0,
  dataset_id: "",
});

const workflowName = (id: string) => workflows.value.find((w) => w.id === id)?.name ?? id;
const presetLabel = (expr: string) => presets.find((p) => p.value === expr)?.label ?? "自定义 Cron";

async function load(): Promise<void> {
  if (!session.currentProjectId) return;
  error.value = "";
  const [s, w, d] = await Promise.all([
    api<{ items: Schedule[] }>(`/api/v1/projects/${session.currentProjectId}/schedules`),
    api<{ items: Workflow[] }>(`/api/v1/projects/${session.currentProjectId}/workflows`),
    api<{ items: Dataset[] }>(`/api/v1/projects/${session.currentProjectId}/datasets`),
  ]);
  items.value = s.items ?? [];
  workflows.value = w.items ?? [];
  datasets.value = d.items ?? [];
}

function openCreate(): void {
  form.name = "";
  form.workflow_id = workflows.value[0]?.id ?? "";
  form.preset = "0 8 * * *";
  form.cron_expr = "0 8 * * *";
  form.custom = false;
  form.timezone = "Asia/Shanghai";
  form.misfire_policy = "skip";
  form.overlap_policy = "skip";
  form.concurrency_limit = 1;
  form.timeout_seconds = 0;
  form.dataset_id = "";
  error.value = "";
  dialog.value = true;
}

function onPreset(v: string): void {
  form.preset = v;
  if (!form.custom) form.cron_expr = v;
}

async function save(): Promise<void> {
  saving.value = true;
  error.value = "";
  try {
    const deps: Dep[] = [];
    if (form.dataset_id) deps.push({ depends_on_type: "dataset", depends_on_id: form.dataset_id });
    await api(`/api/v1/projects/${session.currentProjectId}/schedules`, {
      method: "POST",
      body: JSON.stringify({
        name: form.name,
        workflow_id: form.workflow_id,
        cron_expr: form.cron_expr,
        timezone: form.timezone,
        misfire_policy: form.misfire_policy,
        overlap_policy: form.overlap_policy,
        concurrency_limit: form.concurrency_limit,
        timeout_seconds: form.timeout_seconds,
        dependencies: deps,
      }),
    });
    dialog.value = false;
    hint.value = "调度已保存。将使用已发布工作流版本，不会自动执行草稿。";
    await load();
  } catch (e) {
    error.value = (e as ApiError).message ?? "保存失败";
  } finally {
    saving.value = false;
  }
}

async function toggle(row: Schedule, on: boolean): Promise<void> {
  await api(`/api/v1/schedules/${row.id}`, { method: "PATCH", body: JSON.stringify({ enabled: on }) });
  await load();
}

async function trigger(row: Schedule): Promise<void> {
  error.value = "";
  hint.value = "";
  try {
    await api(`/api/v1/schedules/${row.id}/trigger`, { method: "POST", body: "{}" });
    hint.value = "已触发一次运行（使用已发布版本）。若已有运行未结束且策略为跳过，则不会重复投递。";
  } catch (e) {
    error.value = (e as ApiError).message ?? "触发失败";
  }
}

function formatTime(v?: string | null): string {
  if (!v) return "—";
  const d = new Date(v);
  if (Number.isNaN(d.getTime())) return v;
  return new Intl.DateTimeFormat("zh-CN", { timeZone: "Asia/Shanghai", dateStyle: "short", timeStyle: "medium" }).format(d);
}

const canSave = computed(() => form.name && form.workflow_id && form.cron_expr);

onMounted(load);
watch(() => session.currentProjectId, load);
</script>

<template>
  <main class="page" data-testid="schedules-page">
    <h2>调度</h2>
    <p class="hint">用中文选项配置定时、时区、错过窗口和重叠策略。调度只执行已发布的工作流版本；同一时间默认只允许一次运行，不会在进程失联后盲目重放 Sink。</p>
    <el-button type="primary" data-testid="new-schedule" @click="openCreate">新建调度</el-button>
    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" class="gap" data-testid="schedule-error" />
    <el-alert v-if="hint" :title="hint" type="info" show-icon :closable="true" class="gap" data-testid="schedule-hint" />
    <el-table :data="items" class="gap" empty-text="还没有调度。" data-testid="schedule-table">
      <el-table-column prop="name" label="名称" />
      <el-table-column label="工作流">
        <template #default="{ row }">{{ workflowName(row.workflow_id) }}</template>
      </el-table-column>
      <el-table-column label="周期">
        <template #default="{ row }">{{ presetLabel(row.cron_expr) }}</template>
      </el-table-column>
      <el-table-column prop="timezone" label="时区" width="140" />
      <el-table-column label="下次运行" width="180">
        <template #default="{ row }">{{ formatTime(row.next_run_at) }}</template>
      </el-table-column>
      <el-table-column label="启用" width="90">
        <template #default="{ row }">
          <el-switch :model-value="row.enabled" @change="(v: boolean) => toggle(row, v)" />
        </template>
      </el-table-column>
      <el-table-column label="说明">
        <template #default="{ row }">{{ row.last_skip_reason }}</template>
      </el-table-column>
      <el-table-column label="操作" width="140">
        <template #default="{ row }">
          <el-button size="small" data-testid="trigger-schedule" @click="trigger(row)">立即运行</el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-dialog v-model="dialog" title="新建调度" width="600px">
      <el-form label-position="top">
        <el-form-item label="名称" required>
          <el-input v-model="form.name" data-testid="schedule-name" />
        </el-form-item>
        <el-form-item label="工作流" required>
          <div data-testid="schedule-workflow">
            <el-select v-model="form.workflow_id" style="width: 100%" placeholder="选择已发布的工作流">
              <el-option v-for="w in workflows" :key="w.id" :label="w.name" :value="w.id" />
            </el-select>
          </div>
        </el-form-item>
        <el-form-item label="运行周期" required>
          <div data-testid="schedule-preset">
            <el-select :model-value="form.preset" style="width: 100%" :disabled="form.custom" @change="onPreset">
              <el-option v-for="p in presets" :key="p.value" :label="p.label" :value="p.value" />
            </el-select>
          </div>
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="form.custom">使用自定义 Cron（高级）</el-checkbox>
        </el-form-item>
        <el-form-item v-if="form.custom" label="Cron 表达式">
          <el-input v-model="form.cron_expr" data-testid="schedule-cron" placeholder="分 时 日 月 星期，例如 0 8 * * *" />
        </el-form-item>
        <el-form-item label="时区">
          <div data-testid="schedule-tz">
            <el-select v-model="form.timezone" style="width: 100%">
              <el-option label="Asia/Shanghai（中国标准时间）" value="Asia/Shanghai" />
              <el-option label="UTC" value="UTC" />
            </el-select>
          </div>
        </el-form-item>
        <el-form-item label="错过窗口">
          <div data-testid="schedule-misfire">
            <el-select v-model="form.misfire_policy" style="width: 100%">
              <el-option label="跳过错过的次数，只排下次（推荐）" value="skip" />
              <el-option label="补跑一次最近错过的窗口" value="run_once" />
            </el-select>
          </div>
        </el-form-item>
        <el-form-item label="重叠策略">
          <div data-testid="schedule-overlap">
            <el-select v-model="form.overlap_policy" style="width: 100%">
              <el-option label="已有运行未结束则跳过本次" value="skip" />
              <el-option label="排队等待上一次结束" value="queue" />
            </el-select>
          </div>
        </el-form-item>
        <el-form-item label="数据集发布后触发（可选）">
          <div data-testid="schedule-dep">
            <el-select v-model="form.dataset_id" clearable style="width: 100%" placeholder="不依赖发布事件">
              <el-option v-for="d in datasets" :key="d.id" :label="d.name" :value="d.id" />
            </el-select>
          </div>
        </el-form-item>
      </el-form>
      <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" />
      <template #footer>
        <el-button @click="dialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" :disabled="!canSave" data-testid="schedule-save" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </main>
</template>

<style scoped>
.page { padding: 24px; }
.hint { color: #606266; }
.gap { margin-top: 12px; }
</style>
