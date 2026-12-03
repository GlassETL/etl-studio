import { createRouter, createWebHistory } from "vue-router";
import { getToken } from "@/api/client";

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/login", name: "login", component: () => import("@/views/LoginView.vue"), meta: { public: true } },
    { path: "/verify", name: "verify", component: () => import("@/views/VerifyView.vue"), meta: { public: true } },
    {
      path: "/",
      component: () => import("@/views/AppShell.vue"),
      children: [
        { path: "", name: "workbench", component: () => import("@/views/WorkbenchView.vue") },
        { path: "data/files", name: "files", component: () => import("@/views/data/FilesView.vue") },
        { path: "data/connections", name: "connections", component: () => import("@/views/data/ConnectionsView.vue") },
        { path: "data/datasets", name: "datasets", component: () => import("@/views/data/DatasetsView.vue") },
        { path: "workflows", name: "workflows", component: () => import("@/views/workflows/ListView.vue") },
        { path: "workflows/:id", name: "workflow-editor", component: () => import("@/views/workflows/EditorView.vue") },
        { path: "runs", name: "runs", component: () => import("@/views/PlaceholderView.vue"), meta: { title: "运行中心", hint: "运行列表与事件将在后续里程碑提供。工作流导入与执行 API 已在服务端就绪。" } },
      ],
    },
  ],
});

router.beforeEach((to) => {
  if (to.meta.public) return true;
  if (!getToken()) return { name: "login", query: { redirect: to.fullPath } };
  return true;
});

export default router;
