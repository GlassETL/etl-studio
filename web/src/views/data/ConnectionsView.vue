<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
import { api, type ApiError } from "@/api/client";
import { useSessionStore } from "@/stores/session";

type Field = { name: string; label_zh: string; widget: string; example?: string; required?: boolean; secret?: boolean; help_zh?: string };
type ConnType = { type: string; title_zh: string; description_zh: string; fields: Field[] };
type Connection = { id: string; name: string; type: string; config: Record<string, unknown>; has_secret: boolean };

const session = useSessionStore();
const types = ref<ConnType[]>([]);
const items = ref<Connection[]>([]);
const error = ref("");
const testMsg = ref("");
const testOk = ref<boolean | null>(null);
const saving = ref(false);
const testing = ref(false);
const dialog = ref(false);
const form = reactive<{ name: string; type: string; values: Record<string, string> }>({ name: "", type: "mysql", values: {} });

const currentType = computed(() => types.value.find((t) => t.type === form.type));

async function loadTypes(): Promise<void> {
  const res = await api<{ items: ConnType[] }>("/api/v1/connection-types");
  types.value = res.items ?? [];
}

async function load(): Promise<void> {
  if (!session.currentProjectId) return;
  error.value = "";
  const res = await api<{ items: Connection[] }>(`/api/v1/projects/${session.currentProjectId}/connections`);
  items.value = res.items ?? [];
}

function openCreate(): void {
  form.name = "";
  form.type = types.value[0]?.type ?? "mysql";
  form.values = {};
  testMsg.value = "";
  testOk.value = null;
  error.value = "";
  dialog.value = true;
}

function typeTitle(t: string): string {
  return types.value.find((x) => x.type === t)?.title_zh ?? t;
}

async function save(): Promise<void> {
  error.value = "";
  saving.value = true;
  try {
    const body: Record<string, unknown> = { name: form.name, type: form.type, ...form.values };
    await api(`/api/v1/projects/${session.currentProjectId}/connections`, {
      method: "POST",
      body: JSON.stringify(body),
    });
    dialog.value = false;
    await load();
  } catch (e) {
    error.value = (e as ApiError).message ?? "保存失败";
  } finally {
    saving.value = false;
  }
}

async function test(id: string): Promise<void> {
  testMsg.value = "";
  testOk.value = null;
  testing.value = true;
  try {
    const res = await api<{ ok: boolean; message: string }>(`/api/v1/connections/${id}/test`, { method: "POST" });
    testOk.value = res.ok;
    testMsg.value = res.message;
  } catch (e) {
    testOk.value = false;
    testMsg.value = (e as ApiError).message ?? "测试失败";
  } finally {
    testing.value = false;
  }
}

onMounted(async () => {
  await loadTypes();
  await load();
});
watch(() => session.currentProjectId, load);
</script>

<template>
  <main class="page" data-testid="connections-page">
    <h2>数据连接</h2>
    <p class="hint">用表单填写主机、端口和账号即可。密码只在保存或测试时提交，之后不会再显示，也不会出现在接口返回中。</p>
    <el-button type="primary" data-testid="new-connection" @click="openCreate">新建连接</el-button>
    <el-alert v-if="testMsg" :title="testMsg" :type="testOk ? 'success' : 'error'" show-icon :closable="false" class="gap" data-testid="test-result" />
    <el-table :data="items" class="gap" empty-text="还没有连接。" data-testid="connections-table">
      <el-table-column prop="name" label="名称" />
      <el-table-column label="类型" width="140">
        <template #default="{ row }">{{ typeTitle(row.type) }}</template>
      </el-table-column>
      <el-table-column label="主机" >
        <template #default="{ row }">{{ row.config.host ?? "—" }}</template>
      </el-table-column>
      <el-table-column label="已保存密钥" width="120">
        <template #default="{ row }">{{ row.has_secret ? "是（已隐藏）" : "否" }}</template>
      </el-table-column>
      <el-table-column label="操作" width="140">
        <template #default="{ row }">
          <el-button size="small" data-testid="test-connection" @click="test(row.id)">测试连接</el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-dialog v-model="dialog" title="新建连接" width="560px">
      <el-form label-position="top">
        <el-form-item label="连接名称" required>
          <el-input v-model="form.name" data-testid="conn-name" />
        </el-form-item>
        <el-form-item label="连接类型" required>
          <el-select v-model="form.type" data-testid="conn-type" style="width: 100%">
            <el-option v-for="t in types" :key="t.type" :label="t.title_zh" :value="t.type" />
          </el-select>
          <p class="help">{{ currentType?.description_zh }}</p>
        </el-form-item>
        <el-form-item v-for="f in currentType?.fields ?? []" :key="f.name" :label="f.label_zh" :required="f.required">
          <el-input
            v-model="form.values[f.name]"
            :type="f.secret || f.widget === 'password' ? 'password' : 'text'"
            :show-password="f.secret || f.widget === 'password'"
            :placeholder="f.example"
            :data-testid="'conn-field-' + f.name"
          />
          <p v-if="f.help_zh" class="help">{{ f.help_zh }}</p>
        </el-form-item>
      </el-form>
      <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" />
      <template #footer>
        <el-button @click="dialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" data-testid="conn-save" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </main>
</template>

<style scoped>
.page { padding: 24px; }
.hint, .help { color: #606266; margin: 4px 0 0; }
.gap { margin-top: 12px; }
</style>
