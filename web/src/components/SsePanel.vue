<script setup lang="ts">
import { onUnmounted, ref } from "vue";
import { SseReconnectClient, fixtureEventsUrl, fixtureSnapshotUrl } from "@/sse/client";
import type { ConnectionStatus, EventStoreSnapshot, NodeRunState } from "@/sse/types";

const fixtureBase = "/fixture-api";
const status = ref<ConnectionStatus>("idle");
const store = ref<EventStoreSnapshot | undefined>();
const errorMessage = ref("");
const expected = ref<{ lastSequence: number; runStatus: string | null; nodes: NodeRunState[] } | undefined>();
const runId = ref("");
const consistent = ref<boolean | null>(null);
const note = ref("这是本地验证夹具，不是正式引擎或 Studio Server API。引擎目前只完成 M0，没有真实运行事件流。");

let client: SseReconnectClient | undefined;

type CreateRunResponse = {
  run_id: string;
  expected_final: { lastSequence: number; runStatus: string | null; nodes: NodeRunState[] };
  note?: string;
};

async function startVerification(): Promise<void> {
  await stopVerification();
  errorMessage.value = "";
  consistent.value = null;
  const response = await fetch(`${fixtureBase}/runs`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ scenario: "disconnect_gap" }),
  });
  if (!response.ok) {
    errorMessage.value = `无法创建夹具运行：HTTP ${response.status}`;
    return;
  }
  const created = (await response.json()) as CreateRunResponse;
  runId.value = created.run_id;
  expected.value = created.expected_final;
  if (created.note) note.value = created.note;

  client = new SseReconnectClient(created.run_id, {
    eventsUrl: fixtureEventsUrl(created.run_id, fixtureBase),
    snapshotUrl: fixtureSnapshotUrl(created.run_id, fixtureBase),
    backoff: { initialMs: 200, maxMs: 1500, factor: 2 },
    onStatus: (next) => {
      status.value = next;
    },
    onStore: (snapshot) => {
      store.value = snapshot;
      if (expected.value) {
        consistent.value =
          snapshot.lastSequence === expected.value.lastSequence &&
          snapshot.runStatus === expected.value.runStatus &&
          expected.value.nodes.every((node) =>
            snapshot.nodes.some((actual) => actual.nodeId === node.nodeId && actual.status === node.status),
          );
      }
    },
    onError: (message) => {
      errorMessage.value = message;
    },
  });
  client.start();
}

async function stopVerification(): Promise<void> {
  if (client) {
    await client.stop();
    client = undefined;
  }
}

onUnmounted(() => {
  void stopVerification();
});
</script>

<template>
  <div class="panel" data-testid="sse-panel">
    <div class="panel-header">
      <span>SSE 断线重连（夹具）</span>
      <div>
        <el-button type="primary" data-testid="sse-start" @click="startVerification">启动验证</el-button>
        <el-button data-testid="sse-stop" @click="stopVerification">停止</el-button>
      </div>
    </div>
    <div class="panel-body">
      <el-alert class="sse-notice" type="warning" :closable="false" :title="note" />
      <p class="status-pill">
        连接状态：
        <el-tag :type="status === 'open' ? 'success' : status === 'failed' ? 'danger' : 'info'" data-testid="sse-status">
          {{ status }}
        </el-tag>
        <span data-testid="sse-run-id">运行 ID：{{ runId || "未开始" }}</span>
      </p>
      <p>
        已确认序号：
        <span data-testid="sse-last-sequence">{{ store?.lastSequence ?? 0 }}</span>
        ；重连次数：
        <span data-testid="sse-reconnects">{{ store?.reconnectCount ?? 0 }}</span>
        ；缺口次数：
        <span data-testid="sse-gaps">{{ store?.gapCount ?? 0 }}</span>
        ；快照补拉：
        <span data-testid="sse-snapshots">{{ store?.snapshotFetches ?? 0 }}</span>
      </p>
      <p>
        最终状态一致：
        <el-tag
          :type="consistent === true ? 'success' : consistent === false ? 'danger' : 'info'"
          data-testid="sse-consistent"
        >
          {{ consistent === null ? "尚未完成" : consistent ? "是" : "否" }}
        </el-tag>
        ；运行状态：
        <span data-testid="sse-run-status">{{ store?.runStatus ?? "未知" }}</span>
      </p>
      <p v-if="errorMessage" data-testid="sse-error" style="color: #b42318">{{ errorMessage }}</p>
      <el-table :data="store?.nodes ?? []" size="small" empty-text="暂无节点状态">
        <el-table-column prop="nodeId" label="节点" />
        <el-table-column prop="status" label="状态" />
        <el-table-column prop="lastSequence" label="序号" width="80" />
      </el-table>
    </div>
  </div>
</template>
