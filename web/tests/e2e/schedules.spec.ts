import { expect, test, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";

const adminUser = process.env.STUDIO_E2E_USER ?? "admin";
const adminPass = process.env.STUDIO_E2E_PASSWORD ?? "e2e-admin-pass";

async function login(page: Page): Promise<void> {
  await page.goto("/login");
  await page.getByLabel("用户名", { exact: true }).first().fill(adminUser);
  await page.getByLabel("密码", { exact: true }).first().fill(adminPass);
  await page.getByTestId("login-submit").click();
  await expect(page.getByTestId("app-shell")).toBeVisible();
  if (await page.getByTestId("create-project-panel").isVisible()) {
    await page.getByTestId("project-name").locator("input, .el-input__inner").first().fill("调度验收");
    await page.getByTestId("create-project").click();
    await expect(page.getByTestId("create-project-panel")).toHaveCount(0);
  }
}

test.describe("调度中心", () => {
  test.describe.configure({ timeout: 90_000 });
  test("可视化创建调度并手动触发已发布工作流", async ({ page, request }) => {
    await login(page);
    const token = await page.evaluate(() => sessionStorage.getItem("studio_token"));
    const headers = { Authorization: `Bearer ${token}`, "Content-Type": "application/json" };
    const base = "http://127.0.0.1:8788";
    const projects = await request.get(base + "/api/v1/projects", { headers });
    const projectId = ((await projects.json()) as { items: { id: string }[] }).items[0]?.id;
    if (!projectId) throw new Error("no project");
    const stamp = Date.now();
    const wfName = "调度工作流-" + stamp;
    const orders = readFileSync("/workspace/etl-engine/examples/data/orders.csv", "utf8");
    expect((await request.post(`${base}/api/v1/projects/${projectId}/files`, { headers, data: { path: "data/orders.csv", content: orders } })).ok()).toBeTruthy();
    const definition = JSON.parse(readFileSync("/workspace/etl-engine/examples/sku_sales.json", "utf8"));
    const imported = await request.post(`${base}/api/v1/projects/${projectId}/workflows/import`, { headers, data: { name: wfName, definition } });
    const wf = (await imported.json()) as { id: string };
    expect(imported.ok(), JSON.stringify(wf)).toBeTruthy();
    const pub = await request.post(`${base}/api/v1/workflows/${wf.id}/publish`, { headers, data: {} });
    expect(pub.ok(), await pub.text()).toBeTruthy();

    await page.getByTestId("nav-schedules").click();
    await expect(page.getByTestId("schedules-page")).toBeVisible();
    await page.getByTestId("new-schedule").click();
    const name = page.getByTestId("schedule-name");
    const input = name.locator("input, .el-input__inner");
    const schName = "每日调度-" + stamp;
    if ((await input.count()) > 0) await input.first().fill(schName);
    else await name.fill(schName);
    await page.getByTestId("schedule-workflow").click();
    await page.getByRole("option", { name: wfName, exact: true }).click();
    await page.getByTestId("schedule-preset").click();
    await page.getByRole("option", { name: "每天 08:00", exact: true }).click();
    await page.getByTestId("schedule-save").click();
    await expect(page.getByTestId("schedule-table")).toContainText(schName, { timeout: 10_000 });
    await expect(page.getByTestId("schedule-table")).toContainText("每天 08:00");
    await expect(page.getByTestId("schedule-table")).toContainText("Asia/Shanghai");

    const row = page.getByRole("row").filter({ hasText: schName });
    await row.getByTestId("trigger-schedule").click();
    await expect(page.getByTestId("schedule-hint")).toContainText("已触发一次运行", { timeout: 10_000 });
  });
});
