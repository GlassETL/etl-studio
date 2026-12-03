import { fileURLToPath, URL } from "node:url";
import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";

const fixtureProxy = {
  "/api": {
    target: process.env.STUDIO_API_ORIGIN ?? "http://127.0.0.1:8788",
    changeOrigin: true,
  },
  "/fixture-api": {
    target: "http://127.0.0.1:8787",
    changeOrigin: true,
    rewrite: (path: string) => path.replace(/^\/fixture-api/, ""),
  },
};

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  server: {
    port: 5173,
    strictPort: true,
    proxy: fixtureProxy,
  },
  preview: {
    port: 4173,
    strictPort: true,
    proxy: fixtureProxy,
  },
});
