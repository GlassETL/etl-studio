import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { api, getToken, setToken } from "@/api/client";

export type User = { id: string; username: string };
export type Project = { id: string; name: string; role?: string };

export const useSessionStore = defineStore("session", () => {
  const user = ref<User | null>(null);
  const projects = ref<Project[]>([]);
  const currentProjectId = ref<string>("");

  const currentProject = computed(() => projects.value.find((p) => p.id === currentProjectId.value) ?? null);
  const isLoggedIn = computed(() => Boolean(user.value));

  async function login(username: string, password: string): Promise<void> {
    const res = await api<{ token: string; user: User }>("/api/v1/auth/login", {
      method: "POST",
      body: JSON.stringify({ username, password }),
    });
    setToken(res.token);
    user.value = res.user;
    await loadProjects();
  }

  async function logout(): Promise<void> {
    try {
      await api("/api/v1/auth/logout", { method: "POST" });
    } finally {
      setToken("");
      user.value = null;
      projects.value = [];
      currentProjectId.value = "";
    }
  }

  async function restore(): Promise<void> {
    if (!getToken()) return;
    try {
      user.value = await api<User>("/api/v1/auth/me");
      await loadProjects();
    } catch {
      setToken("");
      user.value = null;
    }
  }

  async function loadProjects(): Promise<void> {
    const res = await api<{ items: Project[] }>("/api/v1/projects");
    projects.value = res.items ?? [];
    if (!currentProjectId.value || !projects.value.some((p) => p.id === currentProjectId.value)) {
      currentProjectId.value = projects.value[0]?.id ?? "";
    }
  }

  async function createProject(name: string): Promise<Project> {
    const p = await api<Project>("/api/v1/projects", {
      method: "POST",
      body: JSON.stringify({ name }),
    });
    await loadProjects();
    currentProjectId.value = p.id;
    return p;
  }

  return { user, projects, currentProjectId, currentProject, isLoggedIn, login, logout, restore, loadProjects, createProject };
});
