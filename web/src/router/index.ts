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
        { path: "runs", name: "runs", component: () => import("@/views/runs/ListView.vue") },
        { path: "runs/:id", name: "run-detail", component: () => import("@/views/runs/DetailView.vue") },
        { path: "schedules", name: "schedules", component: () => import("@/views/schedules/ListView.vue") },
        { path: "members", name: "members", component: () => import("@/views/project/MembersView.vue") },
        { path: "lineage", name: "lineage", component: () => import("@/views/governance/LineageView.vue") },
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
