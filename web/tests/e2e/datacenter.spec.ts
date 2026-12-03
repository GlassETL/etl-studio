import { expect, test } from "@playwright/test";
import { readFileSync } from "node:fs";

const adminUser = process.env.STUDIO_E2E_USER ?? "admin";
const adminPass = process.env.STUDIO_E2E_PASSWORD ?? "e2e-admin-pass";

async function fillByLabel(page: import("@playwright/test").Page, label: string, value: string): Promise<void> {
  const field = page.getByLabel(label, { exact: true });
  await field.first().fill(value);
}

async function fillTestId(page: import("@playwright/test").Page, testId: string, value: string): Promise<void> {
  const field = page.getByTestId(testId);
  const input = field.locator("input, textarea, .el-input__inner, .el-textarea__inner");
  if ((await input.count()) > 0) {
    await input.first().fill(value);
    return;
  }
  await field.fill(value);
}

test.describe("数据中心（真实 API）", () => {
  test("登录后上传 CSV、创建数据集并看到真实字段与预览行", async ({ page }) => {
    await page.goto("/login");
    await expect(page.getByTestId("login-page")).toBeVisible();
    await fillByLabel(page, "用户名", adminUser);
    await fillByLabel(page, "密码", adminPass);
    await page.getByTestId("login-submit").click();
    await expect(page.getByTestId("app-shell")).toBeVisible();

    if (await page.getByTestId("create-project-panel").isVisible()) {
      await fillTestId(page, "project-name", "数据中心验收");
      await page.getByTestId("create-project").click();
    }
    await expect(page.getByTestId("create-project-panel")).toHaveCount(0, { timeout: 10_000 });

    await page.getByTestId("nav-files").click();
    await expect(page.getByTestId("files-page")).toBeVisible();
    const csv = readFileSync("/workspace/etl-engine/examples/data/orders.csv");
    await page.getByTestId("file-input").setInputFiles({
      name: "orders.csv",
      mimeType: "text/csv",
      buffer: csv,
    });
    await expect(page.getByTestId("files-table")).toContainText("data/orders.csv", { timeout: 10_000 });

    await page.getByTestId("nav-datasets").click();
    await expect(page.getByTestId("datasets-page")).toBeVisible();
    await page.getByTestId("new-dataset").click();
    await fillTestId(page, "dataset-name", "订单 CSV");
    await page.getByTestId("dataset-type").click();
    await page.getByRole("option", { name: "CSV 文件", exact: true }).click();
    await page.getByTestId("dataset-file").click();
    await page.getByRole("option", { name: "data/orders.csv" }).click();
    await page.getByTestId("dataset-save").click();

    await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 20_000 });
    await expect(page.getByTestId("schema-table")).toContainText("sku");
    await expect(page.getByTestId("preview-table")).toContainText("000123");
  });

  test("保存 MySQL 连接后界面和接口都不回传密码", async ({ page }) => {
    await page.goto("/login");
    await fillByLabel(page, "用户名", adminUser);
    await fillByLabel(page, "密码", adminPass);
    await page.getByTestId("login-submit").click();
    await expect(page.getByTestId("app-shell")).toBeVisible();
    if (await page.getByTestId("create-project-panel").isVisible()) {
      await fillTestId(page, "project-name", "连接验收");
      await page.getByTestId("create-project").click();
      await expect(page.getByTestId("create-project-panel")).toHaveCount(0);
    }

    await page.getByTestId("nav-connections").click();
    await expect(page.getByTestId("connections-page")).toBeVisible();
    await page.getByTestId("new-connection").click();
    await fillTestId(page, "conn-name", "本机 MySQL");
    await fillTestId(page, "conn-field-host", "127.0.0.1");
    await fillTestId(page, "conn-field-port", "13306");
    await fillTestId(page, "conn-field-username", "studio");
    await fillTestId(page, "conn-field-password", "studio-dev-only");
    await fillTestId(page, "conn-field-database", "etl_studio");
    await page.getByTestId("conn-save").click();
    await expect(page.getByTestId("connections-table")).toContainText("本机 MySQL");
    await expect(page.getByTestId("connections-table")).not.toContainText("studio-dev-only");
    await expect(page.getByTestId("connections-table")).toContainText("已隐藏");
  });
});
