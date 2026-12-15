import { expect, test } from "@playwright/test";
import { makeTask, mockApi, reviewTask } from "./api";
test("переключение вкладок и уход со страницы дожидаются сохранения", async ({
  page,
}) => {
  const mock = await mockApi(page);
  await page.goto(`/tasks/${mock.id}`);
  await page
    .getByLabel("Нестандартное поле из API", { exact: true })
    .fill("Результат перед сменой вкладки");
  await page.getByRole("tab", { name: "История · 0", exact: true }).click();
  await expect(
    page.getByText("Отправленных версий пока нет", { exact: true }),
  ).toBeVisible();
  expect(mock.getTask().stages[0].draft?.fields.custom_result).toBe(
    "Результат перед сменой вкладки",
  );
  await page.getByRole("tab", { name: "Этап", exact: true }).click();
  await page
    .getByLabel("Нестандартное поле из API", { exact: true })
    .fill("Результат перед уходом к списку");
  await page.getByRole("link", { name: "Мои задания", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Мои задания", exact: true }),
  ).toBeVisible();
  expect(mock.getTask().stages[0].draft?.fields.custom_result).toBe(
    "Результат перед уходом к списку",
  );
});
test("загрузка файла отдельно добавляет ID в актуальный черновик", async ({
  page,
}) => {
  const task = makeTask();
  task.stages[0].require_file = true;
  const mock = await mockApi(page, { task });
  await page.goto(`/tasks/${mock.id}`);
  await page.locator('input[type="file"]').setInputFiles({
    name: "result.txt",
    mimeType: "text/plain",
    buffer: Buffer.from("Мой результат"),
  });
  await expect
    .poll(() => mock.getTask().stages[0].draft?.attachments)
    .toEqual(["f".repeat(32)]);
  expect(mock.requests.find((r) => r.path.endsWith("/files"))?.body).toEqual({
    version: 1,
    stage_id: "custom-stage",
  });
  expect(
    mock.requests.find((r) => r.path.endsWith("/draft"))?.body?.version,
  ).toBe(2);
  await page
    .getByRole("button", { name: "Проверить результат", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Отправить наставнику", exact: true }),
  ).toBeVisible();
  expect(
    mock.requests.find((r) => r.path.endsWith("/check"))?.body?.version,
  ).toBe(3);
});
test("вход через cookie-контракт и реальные счётчики", async ({ page }) => {
  const mock = await mockApi(page, { authenticated: false });
  await page.goto("/login");
  await page.getByLabel("Логин", { exact: true }).fill("trainee");
  await page.getByLabel("Пароль", { exact: true }).fill("correct-password");
  await page.getByRole("button", { name: "Войти", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Мои задания" }),
  ).toBeVisible();
  expect(mock.requests.find((r) => r.path === "/auth/login")?.csrf).toBe("1");
  expect(
    await page.evaluate(() =>
      Object.keys(localStorage).some((key) => /token|session/i.test(key)),
    ),
  ).toBe(false);
});
test("динамический этап: сохранение → проверка → отправка", async ({
  page,
}) => {
  const mock = await mockApi(page);
  await page.goto(`/tasks/${mock.id}`);
  await expect(page.getByText("0 из 2 принято", { exact: true })).toBeVisible();
  await page
    .getByLabel("Нестандартное поле из API", { exact: true })
    .fill("Материал подтверждён основной надписью чертежа");
  await page
    .getByRole("button", { name: "Проверить результат", exact: true })
    .click();
  await expect(
    page
      .getByText("Точность не подтверждена источником", { exact: true })
      .first(),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Отправить наставнику", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Отправить результат", exact: true })
    .click();
  await expect(
    page.getByText("Этап отправлен наставнику", { exact: true }).first(),
  ).toBeVisible();
  const writes = mock.requests.filter(
    (r) =>
      r.path.endsWith("/draft") ||
      r.path.endsWith("/check") ||
      r.path.endsWith("/submit"),
  );
  expect(writes.map((r) => r.body?.version)).toEqual([1, 2, 3]);
  expect(writes[0].body?.fields).toEqual({
    custom_result: "Материал подтверждён основной надписью чертежа",
  });
  await expect(
    page.getByLabel("Нестандартное поле из API", { exact: true }),
  ).toHaveCount(0);
});
test("наставник оценивает все замечания перед принятием", async ({ page }) => {
  const mock = await mockApi(page, { role: "mentor", task: reviewTask() });
  await page.goto(`/tasks/${mock.id}`);
  await expect(
    page.getByRole("button", { name: "Принять этап…", exact: true }),
  ).toBeDisabled();
  await page.getByLabel("Подтвердить", { exact: true }).check();
  await page
    .getByLabel("Комментарий стажёру", { exact: false })
    .fill("Точность проверена по паспорту станка.");
  await expect(
    page.getByRole("button", { name: "Принять этап…", exact: true }),
  ).toBeDisabled();
  await page.getByLabel("Отклонить", { exact: true }).check();
  await page
    .getByRole("button", { name: "Принять этап…", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Подтвердить принятие", exact: true })
    .click();
  await expect(page.getByText("Этап принят", { exact: true })).toBeVisible();
  const review = mock.requests.find((r) => r.path.endsWith("/review"));
  expect(review?.body?.findings).toEqual({ "actual-ai-id": "dismiss" });
  expect(mock.getTask().stages[1].status).toBe("working");
});
test("конфликт версии сохраняет введённый текст и не повторяет запись автоматически", async ({
  page,
}) => {
  const mock = await mockApi(page, { task: makeTask(), conflictOnce: true });
  await page.goto(`/tasks/${mock.id}`);
  const field = page.getByLabel("Нестандартное поле из API", { exact: true });
  await field.fill("Мой незаписанный результат");
  await expect(
    page.getByText("Введённый текст сохранён в форме.", { exact: false }),
  ).toBeVisible();
  await expect(field).toHaveValue("Мой незаписанный результат");
  expect(mock.requests.filter((r) => r.path.endsWith("/draft"))).toHaveLength(
    1,
  );
  await page
    .getByRole("button", { name: "Продолжить с моим черновиком", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Проверить результат", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Отправить наставнику", exact: true }),
  ).toBeVisible();
});
test("узкий экран: навигация доступна, документ не выходит за ширину", async ({
  page,
}) => {
  const mock = await mockApi(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/tasks/${mock.id}`);
  await expect(
    page.getByRole("button", { name: "Открыть меню", exact: true }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await page.getByRole("button", { name: "Открыть меню", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.getByRole("button", { name: "Закрыть", exact: true }).click();
  await page.screenshot({
    path: "test-results/workspace-mobile.png",
    fullPage: true,
  });
});
test("графитовая тёмная тема сохраняет нейтральный фон", async ({ page }) => {
  await mockApi(page);
  await page.addInitScript(() => localStorage.setItem("theme", "dark"));
  await page.goto("/tasks");
  await expect(
    page.getByRole("heading", { name: "Мои задания" }),
  ).toBeVisible();
  expect(
    await page
      .locator("html")
      .evaluate((el) => getComputedStyle(el).backgroundColor),
  ).toBe("rgb(17, 18, 20)");
  await page.screenshot({
    path: "test-results/dashboard-dark.png",
    fullPage: true,
  });
});
