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
    await page.getByTestId("project-name").locator("input, .el-input__inner").first().fill("运行中心验收");
    await page.getByTestId("create-project").click();
    await expect(page.getByTestId("create-project-panel")).toHaveCount(0);
  }
}

test.describe("运行中心", () => {
  test.describe.configure({ timeout: 60_000 });
  test("中途失败时准确显示失败与阻塞节点", async ({ page, request }) => {
    await login(page);
    const token = await page.evaluate(() => sessionStorage.getItem("studio_token"));
    const headers = { Authorization: `Bearer ${token}`, "Content-Type": "application/json" };
    const projects = await request.get("http://127.0.0.1:8788/api/v1/projects", { headers });
    const projectId = ((await projects.json()) as { items: { id: string }[] }).items[0]?.id;
    if (!projectId) throw new Error("no project");
    const csv = await request.get("http://127.0.0.1:8788/api/v1/projects/" + projectId + "/files", { headers });
    // upload orders
    const fs = await import("node:fs");
    const orders = fs.readFileSync("/workspace/etl-engine/examples/data/orders.csv", "utf8");
    const up = await request.post(`http://127.0.0.1:8788/api/v1/projects/${projectId}/files`, {
      headers, data: { path: "data/orders.csv", content: orders },
    });
    expect(up.ok(), await csv.text()).toBeTruthy();
    const def = {
      version: 1, workflow_id: "e2e_mid_fail", name: "中途失败",
      execution: { mode: "debug", materialization: "auto" },
      nodes: [
        { id: "orders", type: "source.csv", version: 1, config: { path: "data/orders.csv", header: true } },
        { id: "valid", type: "transform.filter", version: 1, config: { condition: { field: "quantity", operator: "gt", value: 0 } } },
        { id: "boom", type: "transform.sql", version: 1, config: { sql: "SELECT * FROM input" } },
        { id: "out", type: "sink.csv", version: 1, config: { path: "output/nope.csv", header: true } },
      ],
      edges: [
        { source: "orders", source_port: "out", target: "valid", target_port: "in" },
        { source: "valid", source_port: "out", target: "boom", target_port: "in" },
        { source: "boom", source_port: "out", target: "out", target_port: "in" },
      ],
    };
    const imported = await request.post(`http://127.0.0.1:8788/api/v1/projects/${projectId}/workflows/import`, { headers, data: { name: "中途失败", definition: def } });
    const wf = (await imported.json()) as { id: string };
    const pub = await request.post(`http://127.0.0.1:8788/api/v1/workflows/${wf.id}/publish`, { headers, data: {} });
    const ver = (await pub.json()) as { id: string };
    const created = await request.post(`http://127.0.0.1:8788/api/v1/workflows/${wf.id}/runs`, { headers, data: { version_id: ver.id } });
    const run = (await created.json()) as { id: string };
    for (let i = 0; i < 50; i++) {
      const r = await request.get(`http://127.0.0.1:8788/api/v1/runs/${run.id}`, { headers });
      const body = (await r.json()) as { status: string };
      if (body.status === "failed") break;
      await page.waitForTimeout(200);
    }
    await page.goto("/runs");
    await expect(page.getByTestId("run-list")).toBeVisible();
    await page.goto("/runs/" + run.id);
    await expect(page.getByTestId("run-detail")).toBeVisible();
    await expect(page.getByTestId("run-status")).toContainText("失败");
    await expect(page.getByTestId("node-status-boom")).toContainText("失败");
    await expect(page.getByTestId("node-status-out")).toHaveText(/阻塞|跳过/);
    await expect(page.getByTestId("node-status-orders")).toContainText("成功");
  });
});
