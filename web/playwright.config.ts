import { defineConfig, devices } from "@playwright/test";

const port = 4173;
const baseURL = `http://127.0.0.1:${port}`;

export default defineConfig({
  testDir: "./tests/e2e",
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: 0,
  workers: 1,
  reporter: [["list"]],
  use: {
    baseURL,
    headless: true,
    channel: "chrome",
    trace: "on-first-retry",
    screenshot: "only-on-failure",
  },
  projects: [
    {
      name: "chromium-chrome",
      use: { ...devices["Desktop Chrome"], channel: "chrome" },
    },
  ],
  webServer: [
    {
      command: "node ../fixtures/sse-server.mjs",
      url: "http://127.0.0.1:8787/health",
      reuseExistingServer: !process.env.CI,
      cwd: ".",
      env: { ...process.env, PORT: "8787" },
    },
    {
      command: "go run ./server/cmd/studio",
      url: "http://127.0.0.1:8788/api/v1/health",
      reuseExistingServer: !process.env.CI,
      cwd: "..",
      env: {
        ...process.env,
        STUDIO_LISTEN: "127.0.0.1:8788",
        STUDIO_BOOTSTRAP_USER: "admin",
        STUDIO_BOOTSTRAP_PASSWORD: "e2e-admin-pass",
        STUDIO_ENGINE_BIN: process.env.STUDIO_ENGINE_BIN ?? "/tmp/etl-engine",
        STUDIO_DATA_DIR: process.env.STUDIO_DATA_DIR ?? "/tmp/studio-e2e-data",
        STUDIO_MYSQL_DSN:
          process.env.STUDIO_MYSQL_DSN ??
          "studio:studio-dev-only@tcp(127.0.0.1:13306)/etl_studio?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4&multiStatements=true",
      },
    },
    {
      command: "pnpm preview --host 127.0.0.1 --port 4173",
      url: baseURL,
      reuseExistingServer: !process.env.CI,
      cwd: ".",
    },
  ],
});
