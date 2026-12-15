import { test, expect } from "@playwright/test";
import { mockApi, makeTask } from "./api";

test("mentor sets and clears a deadline using the latest task version", async ({
  page,
}) => {
  const mock = await mockApi(page, { role: "mentor" });
  const writes: Record<string, unknown>[] = [];
  await page.route("**/api/v1/tasks/*/deadline", (route) => {
    const body = route.request().postDataJSON();
    writes.push(body);
    const task = mock.getTask();
    if (body.due_at) task.due_at = body.due_at;
    else delete task.due_at;
    task.version++;
    return route.fulfill({ json: task });
  });
  await page.goto(`/tasks/${mock.id}`);
  await page
    .getByRole("button", { name: "Назначить срок", exact: true })
    .click();
  await page
    .getByLabel("Дата и время", { exact: true })
    .fill("2026-12-20T15:00");
  await page
    .getByRole("button", { name: "Сохранить срок", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Изменить срок", exact: true }),
  ).toBeVisible();
  expect(writes[0].version).toBe(1);
  expect(Date.parse(String(writes[0].due_at))).not.toBeNaN();
  await page
    .getByRole("button", { name: "Изменить срок", exact: true })
    .click();
  await page.getByRole("button", { name: "Снять срок", exact: true }).click();
  await page
    .getByRole("button", { name: "Сохранить срок", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Назначить срок", exact: true }),
  ).toBeVisible();
  expect(writes[1]).toEqual({ version: 2, due_at: null });
});

test("trainee receives sequential hints and must save an attempt before level 3", async ({
  page,
}) => {
  const mock = await mockApi(page);
  let attempt = "";
  await page.route("**/api/v1/tasks/*/stages/*/hints", (route) => {
    const task = mock.getTask(),
      stage = task.stages[0];
    stage.hints ??= {};
    const hints = (stage.hints.custom_result ??= []);
    stage.hints.custom_result = hints;
    hints.push({
      level: hints.length + 1,
      text: `Hint level ${hints.length + 1}`,
    });
    if (hints.length === 3) attempt = stage.draft?.fields.custom_result ?? "";
    task.version++;
    return route.fulfill({ json: task });
  });
  await page.goto(`/tasks/${mock.id}`);
  await expect(
    page.getByRole("button", { name: "Назначить срок", exact: true }),
  ).toHaveCount(0);
  const hint = () => page.getByRole("button", { name: /Подсказка к полю/ });
  await hint().click();
  await expect(page.getByText("Hint level 1", { exact: true })).toBeVisible();
  await hint().click();
  await expect(page.getByText("Hint level 2", { exact: true })).toBeVisible();
  await expect(hint()).toBeDisabled();
  await page
    .getByLabel("Нестандартное поле из API", { exact: true })
    .fill("My attempt");
  await hint().click();
  await expect(page.getByText("Hint level 3", { exact: true })).toBeVisible();
  expect(attempt).toBe("My attempt");
  await expect(hint()).toHaveCount(0);
});

test("document revision retains the original, history opens and OCR highlights a result", async ({
  page,
}) => {
  const task = makeTask();
  const document = {
    id: "original",
    name: "Drawing.png",
    author: "mentor",
    content_type: "image/png",
    size: 68,
    sha256: "a".repeat(64),
    created_at: "2026-12-15T10:00:00Z",
    revision: "A",
    root_id: "original",
  };
  task.documents.push(document);
  const mock = await mockApi(page, { role: "mentor", task });
  let multipart = "",
    lookup: unknown;
  const png = Buffer.from(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Wl6zQAAAABJRU5ErkJggg==",
    "base64",
  );
  await page.route("**/api/v1/tasks/*/files**", (route) => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith("/revisions"))
      return route.fulfill({
        json: { root_id: "original", items: task.documents },
      });
    if (url.pathname.endsWith("/locate")) {
      lookup = route.request().postDataJSON();
      return route.fulfill({
        json: {
          status: "matched",
          sha256: "b".repeat(64),
          matches: [
            {
              method: "local_ocr",
              page: 1,
              quote: "Пятно контакта",
              confidence: 0.91,
              rect: [0.1, 0.2, 0.3, 0.1],
            },
          ],
        },
      });
    }
    if (route.request().method() === "POST") {
      multipart = route.request().postDataBuffer()!.toString();
      task.documents.push({
        ...document,
        id: "revision-b",
        name: "Drawing-v2.png",
        revision: "B",
        supersedes: "original",
        sha256: "b".repeat(64),
      });
      task.version++;
      return route.fulfill({ json: task });
    }
    return route.fulfill({ contentType: "image/png", body: png });
  });
  await page.goto(`/tasks/${mock.id}`);
  await page.getByRole("tab", { name: "Документы · 1", exact: true }).click();
  await page
    .getByRole("button", { name: "Новая редакция", exact: true })
    .click();
  await page.getByLabel("Название редакции *", { exact: true }).fill("B");
  await page.getByLabel("Файл *", { exact: true }).setInputFiles({
    name: "Drawing-v2.png",
    mimeType: "image/png",
    buffer: png,
  });
  await page
    .getByRole("button", { name: "Загрузить документ", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Drawing-v2.png", exact: true }),
  ).toBeVisible();
  expect(multipart).toContain('name="revision"\r\n\r\nB');
  expect(multipart).toContain('name="supersedes"\r\n\r\noriginal');
  expect(task.documents[0]).toEqual(document);
  await page
    .getByRole("button", { name: "История редакций", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Drawing.png", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Закрыть", exact: true }).click();
  await page
    .getByRole("button", { name: "Найти на чертеже", exact: true })
    .click();
  await page
    .getByLabel("Фраза из документа", { exact: true })
    .fill("Пятно контакта");
  await page
    .getByRole("button", { name: "Найти фрагмент", exact: true })
    .click();
  await expect(page.getByText("Пятно контакта", { exact: true })).toBeVisible();
  expect(lookup).toEqual({ query: "Пятно контакта", page: 1 });
  await page
    .getByRole("button", { name: "Открыть фрагмент · страница 1", exact: true })
    .click();
  await expect(
    page.getByLabel("Выделенный фрагмент документа", { exact: true }),
  ).toBeVisible();
});

test("document controls stay within a phone viewport", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 844 });
  const task = makeTask();
  task.documents.push({
    id: "drawing",
    name: "Very-long-drawing-file-name.pdf",
    sha256: "c".repeat(64),
    author: "mentor",
    content_type: "application/pdf",
    size: 50,
    created_at: "2026-12-15T10:00:00Z",
  });
  const mock = await mockApi(page, { role: "mentor", task });
  await page.goto(`/tasks/${mock.id}`);
  await page.getByRole("tab", { name: "Документы · 1", exact: true }).click();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
});
