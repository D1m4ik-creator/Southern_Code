import { expect, test } from "@playwright/test";
import { makeTask, mockApi } from "./api";
import type { Schema } from "../../src/shared/api/types";

test("новые списки сохраняют валидацию и отправляют выбранные ID при назначении", async ({
  page,
}) => {
  await mockApi(page, { role: "mentor" });
  const templates: Schema<"Templates"> = [
    {
      id: "shaft-1",
      name: "Вал 1",
      department: "Технологический отдел",
      steps: [
        {
          title: "Проверка чертежа",
          instructions: "Проверьте материал",
          criteria: ["Материал обоснован"],
        },
      ],
    },
  ];
  await page.route("**/api/v1/templates", (route) =>
    route.fulfill({ json: templates }),
  );
  let assigned: Schema<"CreateTaskInput"> | undefined;
  await page.route("**/api/v1/tasks", async (route) => {
    assigned = route.request().postDataJSON();
    return route.fulfill({ json: { ...makeTask(), title: assigned!.title } });
  });
  await page.goto("/tasks/new");
  await page
    .getByLabel("Название задания *", { exact: true })
    .fill("Проверка новой формы");
  await page
    .getByRole("button", { name: "Назначить задание", exact: true })
    .click();
  const trainee = page.getByRole("combobox", { name: "Стажёр", exact: true });
  const template = page.getByRole("combobox", {
    name: "Шаблон задания",
    exact: true,
  });
  await expect(trainee).toHaveAttribute("aria-invalid", "true");
  await expect(template).toHaveAttribute("aria-invalid", "true");
  await expect(trainee).toBeFocused();
  await trainee.click();
  await page
    .getByRole("option", { name: "Алексей Смирнов", exact: true })
    .click();
  await template.click();
  await expect(
    page.getByRole("option", { name: "Вал 1", exact: true }),
  ).toBeVisible();
  await expect(page.locator('select:not([aria-hidden="true"])')).toHaveCount(0);
  await page.getByRole("option", { name: "Вал 1", exact: true }).click();
  await expect(template).toHaveAttribute("aria-invalid", "false");
  await expect(
    page.getByText("Проверьте материал", { exact: true }),
  ).toBeVisible();
  await template.click();
  await expect(page.getByRole("listbox")).toHaveCSS("opacity", "1");
  await page.screenshot({
    path: "test-results/assignment-select.png",
    fullPage: true,
  });
  await page.keyboard.press("Escape");
  await page
    .getByRole("button", { name: "Назначить задание", exact: true })
    .click();
  await expect(page).toHaveURL(/\/tasks\/[a-f0-9]{32}$/);
  expect(assigned).toEqual({
    title: "Проверка новой формы",
    description: "",
    trainee: "trainee",
    template_id: "shaft-1",
  });
});

test("исполнение детали использует такое же меню", async ({ page }) => {
  const task = makeTask();
  task.context.id = "shaft-2";
  task.context.variants = ["Исполнение А", "Исполнение Б"];
  await mockApi(page, { role: "mentor", task });
  await page.goto(`/tasks/${task.id}`);
  const variant = page.getByRole("combobox", {
    name: "Исполнение",
    exact: true,
  });
  await variant.click();
  await page.getByRole("option", { name: "Исполнение Б", exact: true }).click();
  await expect(variant).toHaveText("Исполнение Б");
  await expect(page.locator('select:not([aria-hidden="true"])')).toHaveCount(0);
});
