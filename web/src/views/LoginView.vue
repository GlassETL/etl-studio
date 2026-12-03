<script setup lang="ts">
import { reactive, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { useSessionStore } from "@/stores/session";
import type { ApiError } from "@/api/client";

const session = useSessionStore();
const router = useRouter();
const route = useRoute();
const form = reactive({ username: "", password: "" });
const error = ref("");
const loading = ref(false);

async function submit(): Promise<void> {
  error.value = "";
  loading.value = true;
  try {
    await session.login(form.username, form.password);
    const redirect = typeof route.query.redirect === "string" ? route.query.redirect : "/";
    await router.replace(redirect);
  } catch (e) {
    error.value = (e as ApiError).message ?? "登录失败";
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <div class="login-page" data-testid="login-page">
    <el-card class="login-card">
      <h1>ETL Studio</h1>
      <p class="hint">登录后即可管理数据连接、文件和数据集。不需要编写代码。</p>
      <el-form label-position="top" @submit.prevent="submit">
        <el-form-item label="用户名">
          <el-input id="login-username" v-model="form.username" data-testid="login-username" autocomplete="username" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input id="login-password" v-model="form.password" type="password" show-password data-testid="login-password" autocomplete="current-password" />
        </el-form-item>
        <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" class="err" />
        <el-button type="primary" native-type="submit" :loading="loading" data-testid="login-submit">登录</el-button>
      </el-form>
    </el-card>
  </div>
</template>

<style scoped>
.login-page {
  min-height: 100vh;
  display: grid;
  place-items: center;
  background: #f5f7fa;
}
.login-card {
  width: 420px;
}
.hint {
  color: #606266;
  margin: 0 0 16px;
}
.err {
  margin-bottom: 12px;
}
</style>
