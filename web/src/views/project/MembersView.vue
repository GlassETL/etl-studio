<script setup lang="ts">
import { onMounted, reactive, ref, watch } from "vue";
import { api, type ApiError } from "@/api/client";
import { useSessionStore } from "@/stores/session";

type Member = { user_id: string; username: string; role: string };
type Audit = { id: number; actor_name?: string | null; action: string; resource_id?: string | null; result: string; created_at: string };

const labels: Record<string, string> = {
  owner: "所有者", admin: "管理员", editor: "编辑者", viewer: "只读",
  "project.create": "创建项目", "member.add": "添加成员", "member.update": "变更角色", "member.remove": "移除成员",
  "workflow.create": "创建工作流", "workflow.import": "导入工作流", "workflow.publish": "发布工作流", "workflow.draft.save": "保存草稿",
  "workflow.version.restore": "回滚到草稿", "connection.create": "创建连接", "dataset.create": "创建数据集",
  "dataset.publish": "发布数据集", "run.create": "创建运行", "schedule.create": "创建调度", "artifacts.prune": "清理产物",
  "file.put": "上传文件",
};

const session = useSessionStore();
const members = ref<Member[]>([]);
const audit = ref<Audit[]>([]);
const error = ref("");
const hint = ref("");
const form = reactive({ username: "", role: "editor" });

async function load(): Promise<void> {
  if (!session.currentProjectId) return;
  error.value = "";
  const [m, a] = await Promise.all([
    api<{ items: Member[] }>(`/api/v1/projects/${session.currentProjectId}/members`),
    api<{ items: Audit[] }>(`/api/v1/projects/${session.currentProjectId}/audit`),
  ]);
  members.value = m.items ?? [];
  audit.value = a.items ?? [];
}

async function add(): Promise<void> {
  error.value = "";
  try {
    const res = await api<{ items: Member[] }>(`/api/v1/projects/${session.currentProjectId}/members`, {
      method: "POST",
      body: JSON.stringify({ username: form.username, role: form.role }),
    });
    members.value = res.items ?? [];
    hint.value = "已添加成员。只读成员不能修改或发布；管理员可管理成员和清理。";
    form.username = "";
    await load();
  } catch (e) {
    error.value = (e as ApiError).message ?? "添加失败";
  }
}

async function changeRole(row: Member, role: string): Promise<void> {
  if (row.role === "owner") return;
  await api(`/api/v1/projects/${session.currentProjectId}/members/${row.user_id}`, { method: "PATCH", body: JSON.stringify({ role }) });
  await load();
}

async function remove(row: Member): Promise<void> {
  if (row.role === "owner") return;
  await api(`/api/v1/projects/${session.currentProjectId}/members/${row.user_id}`, { method: "DELETE" });
  await load();
}

function actionLabel(a: string): string {
  return labels[a] || a;
}

onMounted(load);
watch(() => session.currentProjectId, load);
</script>

<template>
  <main class="page" data-testid="members-page">
    <h2>成员与审计</h2>
    <p class="hint">项目相互隔离。只读成员可以查看，但不能修改草稿、发布或清理。并发保存同一份草稿时，旧修订会被拒绝，不会覆盖他人修改。凭证和密码不会出现在接口或审计记录中。</p>
    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" class="gap" data-testid="members-error" />
    <el-alert v-if="hint" :title="hint" type="info" show-icon :closable="true" class="gap" />

    <h3>成员</h3>
    <div class="bar">
      <el-input v-model="form.username" data-testid="member-username" placeholder="已注册用户名" style="width: 200px" />
      <div data-testid="member-role">
        <el-select v-model="form.role" style="width: 140px">
          <el-option label="管理员" value="admin" />
          <el-option label="编辑者" value="editor" />
          <el-option label="只读" value="viewer" />
        </el-select>
      </div>
      <el-button type="primary" data-testid="member-add" @click="add">添加成员</el-button>
    </div>
    <el-table :data="members" class="gap" data-testid="member-table">
      <el-table-column prop="username" label="用户" />
      <el-table-column label="角色" width="160">
        <template #default="{ row }">{{ labels[row.role] || row.role }}</template>
      </el-table-column>
      <el-table-column label="操作" width="220">
        <template #default="{ row }">
          <template v-if="row.role !== 'owner'">
            <el-button size="small" @click="changeRole(row, 'editor')">设为编辑者</el-button>
            <el-button size="small" @click="remove(row)">移除</el-button>
          </template>
        </template>
      </el-table-column>
    </el-table>

    <h3>审计</h3>
    <p class="hint">只记录动作、资源编号和结果，不记录密码或密钥。</p>
    <el-table :data="audit" size="small" class="gap" data-testid="audit-table">
      <el-table-column label="时间" width="200">
        <template #default="{ row }">{{ new Intl.DateTimeFormat("zh-CN", { timeZone: "Asia/Shanghai", dateStyle: "short", timeStyle: "medium" }).format(new Date(row.created_at)) }}</template>
      </el-table-column>
      <el-table-column prop="actor_name" label="操作者" width="120" />
      <el-table-column label="动作">
        <template #default="{ row }">{{ actionLabel(row.action) }}</template>
      </el-table-column>
      <el-table-column prop="resource_id" label="资源" />
      <el-table-column prop="result" label="结果" width="80" />
    </el-table>
  </main>
</template>

<style scoped>
.page { padding: 24px; }
.hint { color: #606266; }
.gap { margin-top: 12px; }
.bar { display: flex; gap: 8px; align-items: center; }
</style>
