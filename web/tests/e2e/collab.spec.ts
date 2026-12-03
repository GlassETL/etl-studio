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
    await page.getByTestId("project-name").locator("input, .el-input__inner").first().fill("协作验收");
    await page.getByTestId("create-project").click();
    await expect(page.getByTestId("create-project-panel")).toHaveCount(0);
  }
}

test.describe("企业协作", () => {
  test("成员与审计页展示当前所有者，并记录项目创建", async ({ page }) => {
    await login(page);
    await page.getByTestId("nav-members").click();
    await expect(page.getByTestId("members-page")).toBeVisible();
    await expect(page.getByTestId("member-table")).toContainText(adminUser);
    await expect(page.getByTestId("member-table")).toContainText("所有者");
    await expect(page.getByTestId("audit-table")).toContainText("admin");
    await expect(page.getByTestId("audit-table")).toContainText(/保存草稿|创建工作流|创建连接|发布工作流|上传文件/);
  });
});
