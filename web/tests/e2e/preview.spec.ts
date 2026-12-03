import { expect, test, type Page } from "@playwright/test";

const adminUser = process.env.STUDIO_E2E_USER ?? "admin";
const adminPass = process.env.STUDIO_E2E_PASSWORD ?? "e2e-admin-pass";

async function login(page: Page): Promise<void> {
  await page.goto("/login");
  await page.getByLabel("用户名", { exact: true }).first().fill(adminUser);
  await page.getByLabel("密码", { exact: true }).first().fill(adminPass);
  await page.getByTestId("login-submit").click();
  await expect(page.getByTestId("app-shell")).toBeVisible();
  if (await page.getByTestId("create-project-panel").isVisible()) {
    await page.getByTestId("project-name").locator("input, .el-input__inner").first().fill("预览验收");
    await page.getByTestId("create-project").click();
    await expect(page.getByTestId("create-project-panel")).toHaveCount(0);
  }
}

test.describe("编辑预览", () => {
  test.describe.configure({ timeout: 60_000 });
  test("样例预览有明确标识，并显示真实引擎行", async ({ page, request }) => {
    await login(page);
    const token = await page.evaluate(() => sessionStorage.getItem("studio_token"));
    const projects = await request.get("http://127.0.0.1:8788/api/v1/projects", {
      headers: { Authorization: `Bearer ${token}` },
    });
    const plist = (await projects.json()) as { items: { id: string }[] };
    const projectId = plist.items[0]?.id;
    if (!projectId) throw new Error("no project");
    const csv = "id,sku\n1,000123\n2,000456\n";
    const up = await request.post(`http://127.0.0.1:8788/api/v1/projects/${projectId}/files`, {
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      data: { path: "data/preview_orders.csv", content: csv },
    });
    expect(up.ok()).toBeTruthy();
    const def = {
      version: 1,
      workflow_id: "e2e_preview",
      name: "预览样例",
      execution: { mode: "debug", materialization: "auto" },
      nodes: [
        {
          id: "orders",
          type: "source.csv",
          version: 1,
          config: {
            path: "data/preview_orders.csv",
            header: true,
            columns: [
              { name: "id", type: "INTEGER" },
              { name: "sku", type: "VARCHAR" },
            ],
          },
        },
      ],
      edges: [],
    };
    const imported = await request.post(`http://127.0.0.1:8788/api/v1/projects/${projectId}/workflows/import`, {
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      data: { name: "预览样例", definition: def },
    });
    expect(imported.ok()).toBeTruthy();
    const wf = (await imported.json()) as { id: string };
    await page.goto(`/workflows/${wf.id}`);
    await expect(page.getByTestId("workflow-editor")).toBeVisible();
    await page.getByTestId("canvas-node-item").filter({ hasText: "source.csv" }).click();
    await expect(page.getByTestId("preview-panel")).toBeVisible();
    await expect(page.getByTestId("preview-mode")).toContainText("样例预览");
    await expect(page.getByTestId("preview-mode")).toContainText("完整预览");
    await page.getByTestId("preview-start").click();
    await expect(page.getByTestId("preview-warning")).toContainText("样例预览");
    await expect(page.getByTestId("preview-table")).toBeVisible({ timeout: 20_000 });
    await expect(page.getByTestId("preview-table")).toContainText("000123");
  });
});
