import { readFile } from "node:fs/promises";
import { expect, test } from "@playwright/test";
import { makeTask, mockApi, reviewTask } from "./api";

function acceptedTask() {
  const task = reviewTask();
  task.stages[0].status = "accepted";
  task.stages[1].status = "working";
  return task;
}

test("до первой приёмки доступна история Markdown, генерация отключена", async ({
  page,
}) => {
  const mock = await mockApi(page, { task: makeTask() });
  await page.route("**/api/v1/tasks/*/export", (route) =>
    route.fulfill({
      contentType: "text/markdown",
      headers: {
        "Content-Disposition": 'attachment; filename="history-from-server.md"',
      },
      body: "# История задания",
    }),
  );
  await page.goto(`/tasks/${mock.id}`);
  await page.getByRole("button", { name: "Отчёт", exact: true }).click();
  const modal = page.getByRole("dialog");
  await expect(
    modal.getByRole("button", { name: "Сформировать и скачать", exact: true }),
  ).toBeDisabled();
  await expect(modal.getByRole("status")).toContainText(
    "после принятия первого этапа",
  );
  const downloading = page.waitForEvent("download");
  await modal
    .getByRole("button", { name: "Скачать историю (.md)", exact: true })
    .click();
  const file = await downloading;
  expect(file.suggestedFilename()).toBe("history-from-server.md");
  expect(
    mock.requests.some((request) => request.path.endsWith("/report")),
  ).toBe(false);
});

for (const format of ["docx", "pdf"] as const) {
  test(`отчёт ${format}: POST с CSRF, ожидание и бинарный файл с именем сервера`, async ({
    page,
  }) => {
    const mock = await mockApi(page, { task: acceptedTask() });
    const bytes =
      format === "pdf"
        ? Buffer.from("%PDF-1.7\nreport bytes")
        : Buffer.from([80, 75, 3, 4, 1, 2, 3, 4]);
    let body: unknown;
    let release!: () => void;
    const ready = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route("**/api/v1/tasks/*/report", async (route) => {
      expect(route.request().method()).toBe("POST");
      expect(route.request().headers()["x-csrf-protection"]).toBe("1");
      body = route.request().postDataJSON();
      await ready;
      return route.fulfill({
        contentType:
          format === "pdf"
            ? "application/pdf"
            : "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
        headers: {
          "Content-Disposition": `attachment; filename="server-report-v42.${format}"`,
        },
        body: bytes,
      });
    });
    await page.goto(`/tasks/${mock.id}`);
    await page.getByRole("button", { name: "Отчёт", exact: true }).click();
    const modal = page.getByRole("dialog");
    if (format === "pdf") {
      await modal.getByRole("combobox", { name: "Формат отчёта" }).click();
      await page
        .getByRole("option", { name: "PDF (.pdf)", exact: true })
        .click();
    }
    const downloading = page.waitForEvent("download");
    const generate = modal.getByRole("button", {
      name: "Сформировать и скачать",
      exact: true,
    });
    await generate.click();
    await expect(generate).toBeDisabled();
    await expect(modal.getByRole("status")).toContainText("Готовим файл");
    release();
    const file = await downloading;
    expect(file.suggestedFilename()).toBe(`server-report-v42.${format}`);
    expect(await readFile((await file.path())!)).toEqual(bytes);
    expect(body).toEqual({ format });
    expect(mock.getTask().version).toBe(1);
    await expect(modal).toHaveCount(0);
  });
}

test("ошибка модели не скачивает JSON как файл и сохраняет Markdown", async ({
  page,
}) => {
  const mock = await mockApi(page, { task: acceptedTask() });
  await page.route("**/api/v1/tasks/*/report", (route) =>
    route.fulfill({
      status: 503,
      json: { error: { code: "ai_disabled", message: "Подключите GigaChat" } },
    }),
  );
  await page.route("**/api/v1/tasks/*/export", (route) =>
    route.fulfill({ contentType: "text/markdown", body: "# История" }),
  );
  await page.goto(`/tasks/${mock.id}`);
  await page.getByRole("button", { name: "Отчёт", exact: true }).click();
  const modal = page.getByRole("dialog");
  await modal
    .getByRole("button", { name: "Сформировать и скачать", exact: true })
    .click();
  await expect(modal.getByRole("alert")).toContainText("GigaChat не подключён");
  const downloading = page.waitForEvent("download");
  await modal
    .getByRole("button", { name: "Скачать историю (.md)", exact: true })
    .click();
  expect((await downloading).suggestedFilename()).toBe(`task-${mock.id}.md`);
});
