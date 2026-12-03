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
    await page.getByTestId("project-name").locator("input, .el-input__inner").first().fill("数据集发布验收");
    await page.getByTestId("create-project").click();
    await expect(page.getByTestId("create-project-panel")).toHaveCount(0);
  }
}

test.describe("数据集发布", () => {
  test.describe.configure({ timeout: 90_000 });

  test("从成功运行发布版本、预览真实行，清理不误删已发布数据", async ({ page, request }) => {
    await login(page);
    const token = await page.evaluate(() => sessionStorage.getItem("studio_token"));
    const headers = { Authorization: `Bearer ${token}`, "Content-Type": "application/json" };
    const base = "http://127.0.0.1:8788";
    const projects = await request.get(base + "/api/v1/projects", { headers });
    const projectId = ((await projects.json()) as { items: { id: string }[] }).items[0]?.id;
    if (!projectId) throw new Error("no project");
    const stamp = Date.now();
    const datasetName = "销量发布结果-" + stamp;
    const downName = "下游绑定-" + stamp;
    const down = await request.post(`${base}/api/v1/projects/${projectId}/workflows`, {
      headers, data: { name: downName },
    });
    expect(down.ok(), await down.text()).toBeTruthy();

    const orders = readFileSync("/workspace/etl-engine/examples/data/orders.csv", "utf8");
    const up = await request.post(`${base}/api/v1/projects/${projectId}/files`, {
      headers, data: { path: "data/orders.csv", content: orders },
    });
    expect(up.ok(), await up.text()).toBeTruthy();
    const definition = JSON.parse(readFileSync("/workspace/etl-engine/examples/sku_sales.json", "utf8"));
    const imported = await request.post(`${base}/api/v1/projects/${projectId}/workflows/import`, {
      headers, data: { name: "销量发布源", definition },
    });
    const wf = (await imported.json()) as { id: string };
    expect(imported.ok(), JSON.stringify(wf)).toBeTruthy();
    const pub = await request.post(`${base}/api/v1/workflows/${wf.id}/publish`, { headers, data: {} });
    const ver = (await pub.json()) as { id: string };
    const created = await request.post(`${base}/api/v1/workflows/${wf.id}/runs`, { headers, data: { version_id: ver.id } });
    const run = (await created.json()) as { id: string };
    for (let i = 0; i < 60; i++) {
      const r = await request.get(`${base}/api/v1/runs/${run.id}`, { headers });
      const body = (await r.json()) as { status: string };
      if (body.status === "succeeded") break;
      if (i === 59) throw new Error("run did not succeed: " + body.status);
      await page.waitForTimeout(250);
    }

    await page.goto("/data/datasets");
    await expect(page.getByTestId("datasets-page")).toBeVisible();
    await page.getByTestId("new-dataset").click();
    const nameInput = page.getByTestId("dataset-name");
    const nameField = nameInput.locator("input, .el-input__inner");
    if ((await nameField.count()) > 0) await nameField.first().fill(datasetName);
    else await nameInput.fill(datasetName);
    await page.getByTestId("dataset-type").click();
    await page.getByRole("option", { name: "ETL 发布结果", exact: true }).click();
    await page.getByTestId("dataset-save").click();

    await expect(page.getByTestId("publish-panel")).toBeVisible({ timeout: 15_000 });
    await page.getByTestId("open-publish").click();
    await page.getByTestId("publish-run").click();
    await page.getByRole("option").filter({ hasText: run.id }).first().click();
    await page.getByTestId("publish-artifact").click();
    const sinkOpt = page.getByRole("option").filter({ hasText: "output / out" });
    const salesOpt = page.getByRole("option").filter({ hasText: "sales / out" });
    if (await sinkOpt.count()) {
      await sinkOpt.first().click();
    } else {
      await salesOpt.first().click();
    }
    await page.getByTestId("publish-submit").click();

    await expect(page.getByTestId("version-table")).toContainText("v1", { timeout: 20_000 });
    await expect(page.getByTestId("version-table")).toContainText("已发布");
    await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 20_000 });
    await expect(page.getByTestId("preview-panel")).toContainText("published_dataset");
    await expect(page.getByTestId("preview-panel")).toContainText("已发布版本 v1");
    await expect(page.getByTestId("preview-table")).not.toHaveText(/^$/);

    await page.getByTestId("bind-workflow").click();
    await page.getByRole("option", { name: downName, exact: true }).click();
    await page.getByTestId("bind-mode").click();
    await page.getByRole("option", { name: "始终使用最新已发布版本", exact: true }).click();
    await page.getByTestId("save-binding").click();
    await expect(page.getByTestId("binding-table")).toContainText("始终使用最新已发布版本", { timeout: 10_000 });

    await page.getByTestId("prune-plan").click();
    await expect(page.getByTestId("prune-plan-panel")).toBeVisible({ timeout: 10_000 });
    await expect(page.getByTestId("prune-plan-panel")).toContainText("已发布数据不会被删除", { timeout: 20_000 });
    await page.getByTestId("prune-apply").click();
    await expect(page.getByTestId("prune-result")).toContainText("已发布数据不会被删除", { timeout: 20_000 });
    await expect(page.getByTestId("preview-panel")).toBeVisible();
    await expect(page.getByTestId("preview-table")).not.toHaveText(/^$/);
  });
});
