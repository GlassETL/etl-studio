<script setup lang="ts">
import { computed, ref } from "vue";
import { DEMO_CATEGORY_LABELS, DEMO_NODE_TYPES, NODE_DND_MIME, type DemoNodeType } from "@/canvas/demo-nodes";

const emit = defineEmits<{
  add: [nodeType: DemoNodeType];
}>();

const keyword = ref("");

const filtered = computed(() => {
  const text = keyword.value.trim().toLowerCase();
  return DEMO_NODE_TYPES.filter((item) => {
    if (!text) return true;
    return [item.label, item.type, item.description].join(" ").toLowerCase().includes(text);
  });
});

const groups = computed(() => {
  const result: { category: DemoNodeType["category"]; label: string; items: DemoNodeType[] }[] = [];
  for (const category of ["input", "transform", "output"] as const) {
    const items = filtered.value.filter((item) => item.category === category);
    if (items.length) {
      result.push({ category, label: DEMO_CATEGORY_LABELS[category], items });
    }
  }
  return result;
});

function onDragStart(event: DragEvent, item: DemoNodeType): void {
  if (!event.dataTransfer) return;
  event.dataTransfer.setData(NODE_DND_MIME, JSON.stringify(item));
  event.dataTransfer.effectAllowed = "move";
}
</script>

<template>
  <div class="panel" data-testid="node-palette">
    <div class="panel-header">
      <span>节点库（演示）</span>
    </div>
    <div class="panel-body">
      <el-alert
        class="schema-notice"
        type="warning"
        :closable="false"
        title="这些条目不是引擎 Registry。引擎目前只完成 M0，尚未提供节点目录。"
      />
      <el-input v-model="keyword" clearable placeholder="搜索演示节点" data-testid="palette-search" />
      <div v-for="group in groups" :key="group.category" style="margin-top: 12px">
        <h4 style="margin: 0 0 8px; font-size: 12px; color: #6b7280">{{ group.label }}</h4>
        <div
          v-for="item in group.items"
          :key="item.type"
          class="palette-item"
          draggable="true"
          :data-testid="`palette-${item.type}`"
          @dragstart="onDragStart($event, item)"
        >
          <strong>{{ item.label }}</strong>
          <small>{{ item.description }}</small>
          <el-button size="small" text type="primary" @click="emit('add', item)">添加到画布</el-button>
        </div>
      </div>
    </div>
  </div>
</template>
