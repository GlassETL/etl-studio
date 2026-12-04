<script setup lang="ts">
import { useSessionStore } from "@/stores/session";
const session = useSessionStore();
</script>

<template>
  <main class="page">
    <h2>工作台</h2>
    <p>当前项目：{{ session.currentProject?.name }}。请从左侧或顶部进入数据中心，先准备文件或连接，再创建数据集。默认路径使用表单操作，不必编写 SQL 或 JSON。</p>
    <el-row :gutter="16">
      <el-col :span="8">
        <el-card shadow="hover"><h3>文件</h3><p>上传 CSV、Excel、Parquet 或 JSON。</p><el-button type="primary" @click="$router.push('/data/files')">打开文件</el-button></el-card>
      </el-col>
      <el-col :span="8">
        <el-card shadow="hover"><h3>数据连接</h3><p>配置 MySQL、MongoDB、飞书、对象存储（S3 / RustFS）或可选的 ClickHouse。ClickHouse 不是唯一落库方式。密码不会再次显示。</p><el-button type="primary" @click="$router.push('/data/connections')">打开连接</el-button></el-card>
      </el-col>
      <el-col :span="8">
        <el-card shadow="hover"><h3>数据集</h3><p>选择文件或数据表，查看字段并预览行。</p><el-button type="primary" @click="$router.push('/data/datasets')">打开数据集</el-button></el-card>
      </el-col>
    </el-row>
  </main>
</template>

<style scoped>
.page { padding: 24px; }
</style>
