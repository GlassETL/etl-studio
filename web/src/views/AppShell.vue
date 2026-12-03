<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { useSessionStore } from "@/stores/session";
import type { ApiError } from "@/api/client";

const session = useSessionStore();
const router = useRouter();
const projectName = ref("");
const creating = ref(false);
const error = ref("");

onMounted(async () => {
  if (!session.user) await session.restore();
  if (!session.user) await router.replace("/login");
});

async function createProject(): Promise<void> {
  error.value = "";
  if (!projectName.value.trim()) {
    error.value = "请填写项目名称";
    return;
  }
  creating.value = true;
  try {
    await session.createProject(projectName.value.trim());
    projectName.value = "";
  } catch (e) {
    error.value = (e as ApiError).message ?? "创建项目失败";
  } finally {
    creating.value = false;
  }
}

async function logout(): Promise<void> {
  await session.logout();
  await router.push("/login");
}
</script>

<template>
  <div class="app-shell" data-testid="app-shell">
    <header class="top">
      <div class="brand">ETL Studio</div>
      <el-menu mode="horizontal" :ellipsis="false" :router="true" :default-active="$route.path" class="nav">
        <el-menu-item index="/">工作台</el-menu-item>
        <el-menu-item index="/data/files" data-testid="nav-files">文件</el-menu-item>
        <el-menu-item index="/data/connections" data-testid="nav-connections">数据连接</el-menu-item>
        <el-menu-item index="/data/datasets" data-testid="nav-datasets">数据集</el-menu-item>
        <el-menu-item index="/workflows">数据加工</el-menu-item>
        <el-menu-item index="/runs">运行中心</el-menu-item>
        <el-menu-item index="/schedules" data-testid="nav-schedules">调度</el-menu-item>
        <el-menu-item index="/members" data-testid="nav-members">成员与审计</el-menu-item>
        <el-menu-item index="/lineage" data-testid="nav-lineage">数据血缘</el-menu-item>
      </el-menu>
      <div class="right">
        <el-select
          v-if="session.projects.length"
          v-model="session.currentProjectId"
          data-testid="project-select"
          style="width: 200px"
        >
          <el-option v-for="p in session.projects" :key="p.id" :label="p.name" :value="p.id" />
        </el-select>
        <span class="user">{{ session.user?.username }}</span>
        <el-button text @click="logout">退出</el-button>
      </div>
    </header>
    <section v-if="!session.currentProjectId" class="empty" data-testid="create-project-panel">
      <el-card style="max-width: 480px">
        <h2>创建第一个项目</h2>
        <p>项目用于隔离连接、文件和工作流。创建后即可上传 CSV / Parquet 或配置数据连接。</p>
        <el-input v-model="projectName" placeholder="例如：销售分析" data-testid="project-name" />
        <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" style="margin: 12px 0" />
        <el-button type="primary" style="margin-top: 12px" :loading="creating" data-testid="create-project" @click="createProject">创建项目</el-button>
      </el-card>
    </section>
    <router-view v-else />
  </div>
</template>

<style scoped>
.app-shell {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background: #f5f7fa;
}
.top {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 0 16px;
  background: #fff;
  border-bottom: 1px solid #ebeef5;
}
.brand {
  font-weight: 700;
  white-space: nowrap;
}
.nav {
  flex: 1;
  border-bottom: none;
}
.right {
  display: flex;
  align-items: center;
  gap: 8px;
}
.user {
  color: #606266;
}
.empty {
  flex: 1;
  display: grid;
  place-items: center;
  padding: 24px;
}
</style>
