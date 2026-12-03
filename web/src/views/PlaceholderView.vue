<script setup lang="ts">
import { computed } from "vue";
import { useRoute } from "vue-router";
const route = useRoute();
const title = computed(() => String(route.meta.title ?? "即将提供"));
const hint = computed(() => String(route.meta.hint ?? ""));
</script>

<template>
  <main class="page">
    <h2>{{ title }}</h2>
    <el-alert type="info" show-icon :closable="false" :title="hint" />
  </main>
</template>

<style scoped>
.page { padding: 24px; }
</style>
