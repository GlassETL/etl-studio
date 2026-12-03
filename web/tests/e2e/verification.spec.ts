import { expect, test, type Page } from "@playwright/test";

async function fillTestId(page: Page, testId: string, value: string): Promise<void> {
  const field = page.getByTestId(testId);
  const input = field.locator("input, textarea");
  if ((await input.count()) > 0) {
    await input.first().fill(value);
    return;
  }
  await field.fill(value);
}

async function dragPaletteToCanvas(page: Page, testId: string): Promise<void> {
  const source = page.getByTestId(testId);
  const canvas = page.getByTestId("workflow-canvas");
  await source.dragTo(canvas);
}

test.describe("前端技术验证页面", () => {
  test("多面板布局、拖入节点、多端口示例和连线区域可见", async ({ page }) => {
    await page.goto("/verify");
    await expect(page.getByTestId("studio-shell")).toBeVisible();
    await expect(page.getByTestId("main-splitter")).toBeVisible();
    await expect(page.getByTestId("node-palette")).toBeVisible();
    await expect(page.getByTestId("workflow-canvas")).toBeVisible();
    await expect(page.getByTestId("m0-notice")).toBeVisible();

    await dragPaletteToCanvas(page, "palette-demo.transform.filter");
    if ((await page.getByTestId("operator-node").count()) === 0) {
      await page.getByTestId("palette-demo.transform.filter").getByRole("button", { name: "添加到画布" }).click();
    }
    await expect(page.getByTestId("operator-node").first()).toBeVisible();

    await page.getByTestId("add-join-example").click();
    await expect(page.getByText("左右合并").first()).toBeVisible();
    await expect(page.getByText("入: left").first()).toBeVisible();
    await expect(page.getByText("入: right").first()).toBeVisible();
    await expect(page.getByText("出: out").first()).toBeVisible();
  });

  test("动态表单支持条件必填，并对不支持的 schema 报错", async ({ page }) => {
    await page.goto("/verify");
    await expect(page.getByTestId("schema-form-body")).toBeVisible();
    await fillTestId(page, "field-name", "验证配置");
    await page.getByTestId("field-mode").click();
    await page.getByRole("option", { name: "filter", exact: true }).click();
    await page.getByTestId("schema-validate").click();
    await expect(page.getByTestId("schema-errors")).toContainText("condition");

    await page.getByTestId("field-mode").click();
    await page.getByRole("option", { name: "aggregate", exact: true }).click();
    await page.getByTestId("array-add").nth(0).click();
    await fillTestId(page, "field-groupBy-0", "sku");
    await page.getByTestId("array-add").nth(1).click();
    await fillTestId(page, "field-metrics-0-field", "amount");
    await page.getByTestId("field-metrics-0-fn").click();
    await page.getByRole("option", { name: "sum", exact: true }).click();
    await page.getByTestId("schema-validate").click();
    await expect(page.getByTestId("schema-valid")).toBeVisible();

    await page.getByTestId("schema-mode").getByText("不支持特性").click();
    await expect(page.getByTestId("schema-unsupported")).toBeVisible();
    await expect(page.getByTestId("schema-unsupported")).toContainText("$ref");
    await expect(page.getByTestId("schema-unsupported")).toContainText("oneOf");
  });

  test("SSE 夹具断线后能重连并达到一致状态", async ({ page }) => {
    await page.goto("/verify");
    await page.getByRole("tab", { name: "SSE 重连" }).click();
    await expect(page.getByTestId("sse-panel")).toBeVisible();
    await page.getByTestId("sse-start").click();
    await expect(page.getByTestId("sse-run-id")).not.toContainText("未开始", { timeout: 5000 });
    await expect(page.getByTestId("sse-consistent")).toHaveText("是", { timeout: 10000 });
    await expect(page.getByTestId("sse-run-status")).toHaveText("succeeded");
    await expect(page.getByTestId("sse-last-sequence")).toHaveText("8");
    const reconnects = Number(await page.getByTestId("sse-reconnects").innerText());
    const snapshots = Number(await page.getByTestId("sse-snapshots").innerText());
    expect(reconnects).toBeGreaterThanOrEqual(1);
    expect(snapshots).toBeGreaterThanOrEqual(1);
  });
});
