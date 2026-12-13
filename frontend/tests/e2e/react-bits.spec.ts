import { expect, test } from "@playwright/test";
import { mockApi } from "./api";
import type { Schema } from "../../src/shared/api/types";

test("Prompt Bar: плюс выбирает документ, крестик очищает контекст, ошибка сохраняет вопрос", async ({
  page,
}) => {
  await mockApi(page);
  await page.route("**/healthz", (route) =>
    route.fulfill({ json: { status: "ok", assistant: "gigachat" } }),
  );
  await page.route("**/api/v1/tasks/*/stages/*/chat*", (route) =>
    route.request().method() === "GET"
      ? route.fulfill({ json: [] })
      : route.fulfill({
          status: 502,
          json: {
            error: { code: "ai_unavailable", message: "Модель недоступна" },
          },
        }),
  );
  await page.goto("/assistant");
  const prompt = page.locator(".prompt-bar");
  await prompt.getByRole("combobox", { name: "Контекст вопроса" }).click();
  await page
    .getByRole("option", { name: "Чертёж, лист 1", exact: true })
    .click();
  await expect(prompt.locator(".prompt-bar__chip-name")).toHaveText(
    "Чертёж, лист 1",
  );
  await prompt
    .getByRole("button", { name: "Убрать документ из контекста" })
    .click();
  await expect(prompt.locator(".prompt-bar__chip")).toHaveCount(0);
  await expect(
    prompt.getByRole("button", { name: /голос|дикт|модель|размыш/i }),
  ).toHaveCount(0);
  const input = prompt.getByRole("textbox", { name: "Вопрос помощнику" });
  await input.fill("Как проверить материал?");
  await input.press("Enter");
  await expect(
    page.getByRole("alert").filter({ hasText: "Вопрос сохранён в поле" }),
  ).toBeVisible();
  await expect(input).toHaveValue("Как проверить материал?");
  await expect(input).toBeEnabled();
});

test("Lattice Loader и морфинг отправки следуют реальному запросу", async ({
  page,
}) => {
  await mockApi(page);
  await page.route("**/healthz", (route) =>
    route.fulfill({ json: { status: "ok", assistant: "gigachat" } }),
  );
  let release!: () => void;
  const ready = new Promise<void>((resolve) => {
    release = resolve;
  });
  const turns: Schema<"Turns"> = [];
  let requests = 0;
  await page.route("**/api/v1/tasks/*/stages/*/chat*", async (route) => {
    if (route.request().method() === "GET")
      return route.fulfill({ json: turns });
    requests++;
    const body = route.request().postDataJSON();
    expect(body).toEqual({
      question: "Проверь материал",
      document_id: "drawing",
    });
    await ready;
    const turn: Schema<"Turn"> = {
      id: 1,
      task_version: 1,
      question: body.question,
      answer: "Сверьте с чертежом.",
      mode: "gigachat",
      sources: [],
      created_at: "2026-12-13T10:00:00Z",
    };
    turns.push(turn);
    return route.fulfill({ json: turn });
  });
  await page.goto("/assistant");
  await page.getByRole("combobox", { name: "Контекст вопроса" }).click();
  await page
    .getByRole("option", { name: "Чертёж, лист 1", exact: true })
    .click();
  const input = page.getByRole("textbox", { name: "Вопрос помощнику" });
  await input.fill("Проверь материал");
  await input.press("Enter");
  await expect(
    page.locator(".chat-thinking .lattice-loader[data-status=working]"),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Отправить вопрос", exact: true }),
  ).toBeDisabled();
  await expect(input).toBeDisabled();
  await expect(page.locator(".prompt-bar__glyph path")).toHaveAttribute(
    "d",
    /M12\.00 6\.00/,
  );
  await page.screenshot({
    path: "test-results/react-bits-waiting.png",
    fullPage: true,
  });
  release();
  await expect(
    page.getByText("Сверьте с чертежом.", { exact: true }),
  ).toBeVisible();
  await expect(page.locator(".chat-thinking .lattice-loader")).toHaveCount(0);
  await expect(input).toHaveValue("");
  expect(requests).toBe(1);
});

test("Call Chip показывает сохранение, а уведомление — настоящий результат проверки", async ({
  page,
}) => {
  const mock = await mockApi(page);
  let release!: () => void;
  const ready = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/api/v1/tasks/*/stages/*/draft", async (route) => {
    await ready;
    return route.fallback();
  });
  await page.goto(`/tasks/${mock.id}`);
  await page
    .getByLabel("Нестандартное поле из API", { exact: true })
    .fill("Материал проверен по чертежу.");
  await expect(page.locator(".save-indicator .call-chip")).toHaveAttribute(
    "data-status",
    "running",
  );
  release();
  await expect(page.locator(".save-indicator .call-chip")).toHaveAttribute(
    "data-status",
    "done",
  );
  await page
    .getByRole("button", { name: "Проверить результат", exact: true })
    .click();
  const notice = page
    .locator("[data-sonner-toast]")
    .filter({ hasText: "Предварительная проверка завершена" });
  await expect(notice).toBeVisible();
  await expect(notice.locator(".status-mark[data-status=done]")).toBeVisible();
});
