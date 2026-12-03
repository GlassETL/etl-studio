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
    await page.getByTestId("project-name").locator("input, .el-input__inner").first().fill("治理验收");
    await page.getByTestId("create-project").click();
    await expect(page.getByTestId("create-project-panel")).toHaveCount(0);
  }
}

test.describe("数据治理", () => {
  test("血缘页可打开，并说明 OpenMetadata 为可选", async ({ page }) => {
    await login(page);
    await page.getByTestId("nav-lineage").click();
    await expect(page.getByTestId("lineage-page")).toBeVisible();
    await expect(page.getByTestId("om-status")).toContainText(/OpenMetadata|仍可用|不依赖/);
    await expect(page.getByTestId("lineage-assets")).toBeVisible();
  });
});
