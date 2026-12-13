import { expect, test, type Page } from "@playwright/test";
import { admin, mentor, trainee, mockApi } from "./api";
import type { Schema } from "../../src/shared/api/types";

async function adminApi(page: Page, authenticated = true) {
  const mock = await mockApi(page, { role: "admin", authenticated });
  const users: Schema<"AdminUser">[] = [
    admin,
    mentor,
    { ...trainee, supervisor: mentor.login },
  ];
  const writes: {
    method: string;
    path: string;
    body: Record<string, string>;
    csrf?: string;
  }[] = [];
  await page.route("**/api/v1/admin/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const method = request.method();
    if (method === "GET") return route.fulfill({ json: users });
    const body = request.postDataJSON();
    writes.push({
      method,
      path,
      body,
      csrf: request.headers()["x-csrf-protection"],
    });
    if (method === "POST") {
      const user: Schema<"AdminUser"> = {
        login: body.login,
        name: body.name,
        role: body.role,
        ...(body.supervisor ? { supervisor: body.supervisor } : {}),
      };
      users.push(user);
      return route.fulfill({ status: 201, json: user });
    }
    const login = path.split("/")[5];
    const user = users.find((item) => item.login === login)!;
    if (method === "PATCH") user.name = body.name;
    if (method === "PUT") user.supervisor = body.mentor;
    return route.fulfill({ json: user });
  });
  return { mock, writes, users };
}

test("администратор попадает в пользователей и не вызывает учебные ручки", async ({
  page,
}) => {
  const { mock } = await adminApi(page, false);
  await page.goto("/login");
  await page.getByLabel("Логин", { exact: true }).fill("admin");
  await page.getByLabel("Пароль", { exact: true }).fill("test-admin-password");
  await page.getByRole("button", { name: "Войти", exact: true }).click();
  await expect(page).toHaveURL(/\/admin$/);
  await expect(
    page.getByRole("heading", { name: "Пользователи", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "ИИ-помощник", exact: true }),
  ).toHaveCount(0);
  expect(mock.requests.some((request) => request.path === "/dashboard")).toBe(
    false,
  );
  await page.goto("/tasks");
  await expect(page).toHaveURL(/\/admin$/);
  expect(mock.requests.some((request) => request.path === "/dashboard")).toBe(
    false,
  );
  await page.screenshot({ path: "test-results/admin.png", fullPage: true });
});

test("создание, изменение и передача стажёра используют новый контракт", async ({
  page,
}) => {
  const { writes, users } = await adminApi(page);
  await page.goto("/admin");
  await page
    .getByRole("button", { name: "Добавить пользователя", exact: true })
    .click();
  let modal = page.getByRole("dialog");
  await modal.getByLabel("Имя", { exact: true }).fill("Олег Новиков");
  await modal.getByLabel("Логин", { exact: true }).fill("new.mentor");
  await modal.getByLabel("Пароль", { exact: true }).fill("я".repeat(37));
  await modal
    .getByRole("button", { name: "Создать пользователя", exact: true })
    .click();
  await expect(modal.getByRole("alert")).toContainText("от 12 до 72 байт");
  expect(writes).toHaveLength(0);
  await modal.getByLabel("Пароль", { exact: true }).fill("new-mentor-password");
  await modal
    .getByRole("button", { name: "Создать пользователя", exact: true })
    .click();
  await expect(modal).toHaveCount(0);
  expect(writes[0].body).toEqual({
    name: "Олег Новиков",
    login: "new.mentor",
    password: "new-mentor-password",
    role: "mentor",
  });

  await page
    .getByRole("button", { name: "Добавить пользователя", exact: true })
    .click();
  modal = page.getByRole("dialog");
  await modal.getByLabel("Имя", { exact: true }).fill("Ирина Соколова");
  await modal.getByLabel("Логин", { exact: true }).fill("new.trainee");
  await modal
    .getByLabel("Пароль", { exact: true })
    .fill("new-trainee-password");
  await modal
    .getByRole("combobox", { name: "Роль нового пользователя" })
    .click();
  await page.getByRole("option", { name: "Стажёр", exact: true }).click();
  await modal
    .getByRole("button", { name: "Создать пользователя", exact: true })
    .click();
  await expect(modal.getByRole("alert")).toContainText("Выберите наставника");
  await modal
    .getByRole("combobox", { name: "Наставник нового стажёра" })
    .click();
  await page.getByRole("option", { name: "Олег Новиков", exact: true }).click();
  await modal
    .getByRole("button", { name: "Создать пользователя", exact: true })
    .click();
  await expect(modal).toHaveCount(0);
  expect(writes[1].body.supervisor).toBe("new.mentor");

  await page
    .getByRole("button", {
      name: "Изменить пользователя new.trainee",
      exact: true,
    })
    .click();
  modal = page.getByRole("dialog");
  await modal
    .getByLabel("Имя пользователя", { exact: true })
    .fill("Ирина Новая");
  await modal
    .getByLabel("Новый пароль", { exact: true })
    .fill("changed-password-123");
  await modal
    .getByRole("button", { name: "Сохранить изменения", exact: true })
    .click();
  await expect(modal).toHaveCount(0);
  expect(writes[2]).toMatchObject({
    method: "PATCH",
    path: "/api/v1/admin/users/new.trainee",
    body: { name: "Ирина Новая", password: "changed-password-123" },
  });

  await page
    .getByRole("button", {
      name: "Назначить наставника new.trainee",
      exact: true,
    })
    .click();
  modal = page.getByRole("dialog");
  await expect(modal).toContainText("его задания перейдут");
  await modal.getByRole("combobox", { name: "Новый наставник" }).click();
  await page
    .getByRole("option", { name: "Елена Козлова", exact: true })
    .click();
  await modal
    .getByRole("button", { name: "Подтвердить назначение", exact: true })
    .click();
  await expect(modal).toHaveCount(0);
  expect(writes[3]).toMatchObject({
    method: "PUT",
    path: "/api/v1/admin/trainees/new.trainee/mentor",
    body: { mentor: "mentor" },
  });
  expect(users.find((user) => user.login === "new.trainee")?.supervisor).toBe(
    "mentor",
  );
  expect(writes.every((request) => request.csrf === "1")).toBe(true);
});

test("встроенный пароль и администратор не редактируются через форму", async ({
  page,
}) => {
  await adminApi(page);
  await page.goto("/admin");
  await expect(
    page.getByRole("button", {
      name: "Изменить пользователя admin",
      exact: true,
    }),
  ).toHaveCount(0);
  await page
    .getByRole("button", { name: "Изменить пользователя mentor", exact: true })
    .click();
  const modal = page.getByRole("dialog");
  await expect(
    modal.getByText(
      "Пароль встроенной учётной записи меняется в окружении сервера.",
      { exact: true },
    ),
  ).toBeVisible();
  await expect(modal.getByLabel("Новый пароль", { exact: true })).toHaveCount(
    0,
  );
});

test("учебные роли перенаправляются из админки без запроса пользователей", async ({
  page,
}) => {
  const mock = await mockApi(page);
  await page.goto("/admin");
  await expect(page).toHaveURL(/\/tasks$/);
  await expect(
    page.getByRole("heading", { name: "Мои задания", exact: true }),
  ).toBeVisible();
  expect(
    mock.requests.some((request) => request.path.startsWith("/admin/")),
  ).toBe(false);
});
