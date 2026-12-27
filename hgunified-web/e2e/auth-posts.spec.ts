import { expect, test } from "@playwright/test";

test.describe("Auth, Posts, and 404 flow", () => {
  test("signs in with demo account, creates a post, and renders 404 for unknown routes", async ({
    page,
  }) => {
    await page.goto("/signin");

    await page.getByLabel(/Email/i).fill("demo@example.com");
    await page.getByLabel(/Password/i).fill("DemoPass123!");
    await page.getByRole("button", { name: /Sign in/i }).click();

    await expect(page).toHaveURL(/\/$/);
    await expect(page.getByText(/Welcome back/i)).toBeVisible();

    await page.getByRole("link", { name: /Posts/i }).first().click();
    await expect(page).toHaveURL(/\/posts$/);

    const uniqueTitle = `E2E Post ${Date.now()}`;
    await page.getByLabel(/Title/i).fill(uniqueTitle);
    await page.getByLabel(/Content/i).fill("Created from starter Playwright E2E test.");
    await page.getByRole("button", { name: /Create post/i }).click();

    await expect(page.getByText(uniqueTitle)).toBeVisible();

    await page.goto("/this-page-does-not-exist");
    await expect(page.getByText("404")).toBeVisible();
    await expect(page.getByText(/Page not found/i)).toBeVisible();
  });
});
