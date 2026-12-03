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
    await page.getByTestId("project-name").locator("input, .el-input__inner").first().fill("配置交互验收");
    await page.getByTestId("create-project").click();
    await expect(page.getByTestId("create-project-panel")).toHaveCount(0);
  }
}

test.describe("可视化配置交互", () => {
  test.describe.configure({ timeout: 60_000 });
  test("空配置不能发布，字段失效可见，复合连接可在表单中配置", async ({ page }) => {
    await login(page);
    await page.goto("/workflows");
    await expect(page.getByTestId("workflow-list")).toBeVisible();
    await page.getByPlaceholder("工作流名称，例如：销量汇总").fill("配置交互");
    await page.getByTestId("wf-create").click();
    await expect(page.getByTestId("workflow-editor")).toBeVisible();

    await page.getByTestId("add-transform-filter").click();
    await page.getByTestId("canvas-node-item").first().click();
    await expect(page.getByTestId("filter-editor")).toBeVisible();
    await expect(page.getByTestId("empty-config")).toContainText("空配置不能发布");

    await page.getByTestId("wf-publish").click();
    await expect(page.getByTestId("wf-error")).toContainText("空配置不能发布");

    await page.getByTestId("add-source-csv").click();
    await page.getByTestId("add-source-csv").click();
    await page.getByTestId("add-transform-join").click();

    const joinChip = page.getByTestId("canvas-node-item").filter({ hasText: "transform.join" });
    await joinChip.click();
    await expect(page.getByTestId("join-editor")).toBeVisible();
    await page.getByTestId("join-type").click();
    await page.getByRole("option", { name: /内连接/ }).click();
    await page.getByTestId("join-add-key").click();
    await expect(page.getByTestId("join-left-key")).toHaveCount(2);

    const leftSources = page.getByTestId("canvas-node-item").filter({ hasText: "source.csv" });
    await leftSources.nth(0).click();
    await expect(page.getByTestId("generic-schema-form")).toBeVisible();
    await page.getByTestId("schema-path").locator("input, textarea, .el-input__inner").first().fill("data/orders_region.csv");
    await page.getByTestId("add-column").click();
    await page.getByPlaceholder("字段名，例如 sku").nth(0).fill("sku");
    await page.getByTestId("add-column").click();
    await page.getByPlaceholder("字段名，例如 sku").nth(1).fill("region");

    await page.getByTestId("wf-save").click();
    await expect(page.getByTestId("wf-notice")).toContainText("已保存");

    // 画布连线已在 M9 验收。这里用草稿接口补一条上游边，以便表单能检查字段是否失效。
    const workflowId = page.url().split("/").filter(Boolean).pop() as string;
    const token = await page.evaluate(() => sessionStorage.getItem("studio_token"));
    type Draft = { revision: number; definition: { nodes: { id: string; type: string; config?: { columns?: unknown } }[]; edges?: unknown[] }; layout: unknown };
    const draft = await page.evaluate(async ({ workflowId, token }) => {
      const res = await fetch(`/api/v1/workflows/${workflowId}/draft`, { headers: { Authorization: `Bearer ${token}` } });
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    }, { workflowId, token }) as Draft;
    const csv = draft.definition.nodes.find((n) => n.type === "source.csv" && Array.isArray(n.config?.columns));
    const filter = draft.definition.nodes.find((n) => n.type === "transform.filter");
    if (!csv || !filter) throw new Error("expected a declared csv source and a filter");
    draft.definition.edges = [...(draft.definition.edges ?? []), { source: csv.id, source_port: "out", target: filter.id, target_port: "in" }];
    await page.evaluate(async ({ workflowId, token, draft }) => {
      const res = await fetch(`/api/v1/workflows/${workflowId}/draft`, {
        method: "PUT",
        headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
        body: JSON.stringify({ revision: draft.revision, definition: draft.definition, layout: draft.layout }),
      });
      if (!res.ok) throw new Error(await res.text());
    }, { workflowId, token, draft });

    await page.reload();
    await expect(page.getByTestId("workflow-editor")).toBeVisible();
    await page.getByTestId("canvas-node-item").filter({ hasText: "transform.filter" }).click();
    await expect(page.getByTestId("filter-editor")).toBeVisible();
    await page.getByTestId("filter-field").locator(".el-select").click();
    await page.getByRole("option", { name: /sku/ }).click();
    await page.getByTestId("filter-op").click();
    await page.getByRole("option", { name: "等于", exact: true }).click();
    await page.getByPlaceholder("比较值，例如 0").fill("A");
    await expect(page.getByTestId("empty-config")).toHaveCount(0);

    const filterSelect = page.getByTestId("filter-field").locator(".el-select");
    await filterSelect.click();
    await page.keyboard.type("qty");
    await page.keyboard.press("Enter");
    await expect(page.getByTestId("filter-field-stale")).toContainText("字段「qty」在当前输入中不存在");
  });
});
