import { expect, test } from "@playwright/test";
import { mockApi } from "./api";

test("нет сессии: рабочее пространство открывает форму входа", async ({
  page,
}) => {
  await mockApi(page, { authenticated: false });
  await page.goto("/tasks");
  await expect(page).toHaveURL(/\/login\?next=%2Ftasks$/);
  await expect(
    page.getByRole("button", { name: "Войти", exact: true }),
  ).toBeVisible();
});
