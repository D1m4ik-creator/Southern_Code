import { expect, test } from "@playwright/test";
import { mockApi } from "./api";
import type { Schema } from "../../src/shared/api/types";

test("фильтр статусов доступен с клавиатуры, ховер и переключение темы работают", async ({
  page,
}) => {
  await mockApi(page);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto("/tasks");
  const filter = page.getByRole("combobox", { name: "Статус задания" });
  await expect(filter).toHaveText("Все статусы");
  await filter.click();
  await page.getByRole("option", { name: "Завершено", exact: true }).click();
  await expect(filter).toHaveText("Завершено");
  await expect(
    page.getByText("Ничего не найдено", { exact: true }),
  ).toBeVisible();
  await filter.focus();
  await filter.press("Enter");
  await expect(
    page.getByRole("option", { name: "Завершено", exact: true }),
  ).toBeFocused();
  await page.keyboard.press("Home");
  await expect(
    page.getByRole("option", { name: "Все статусы", exact: true }),
  ).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(filter).toHaveText("Все статусы");
  const primary = page.getByRole("link", { name: "Продолжить", exact: true });
  await primary.hover();
  await expect(primary).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
  await expect(primary).toHaveCSS("color", "rgb(0, 123, 48)");
  await page.getByRole("button", { name: "Сменить тему", exact: true }).click();
  await expect(page.locator("html")).toHaveClass(/dark/);
  await primary.hover();
  await expect(primary).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
  await expect(primary).toHaveCSS("border-color", "rgb(255, 255, 255)");
  await expect(primary).toHaveCSS("color", "rgb(255, 255, 255)");
  await expect(page.locator(".sidebar .theme-control__thumb")).toHaveCSS(
    "transform",
    "matrix(1, 0, 0, 1, 22, 0)",
  );
  await filter.click();
  await page.screenshot({
    path: "test-results/status-menu.png",
    fullPage: true,
  });
  await page.keyboard.press("Escape");
});

test("переписка: пустое состояние по центру, Enter отправляет, Shift+Enter добавляет строку", async ({
  page,
}) => {
  await mockApi(page);
  const messages: Schema<"Messages"> = [];
  await page.route("**/api/v1/messages/mentor*", async (route) => {
    if (route.request().method() === "POST") {
      const { text } = route.request().postDataJSON();
      const message: Schema<"Message"> = {
        id: messages.length + 1,
        from: "trainee",
        to: "mentor",
        text,
        created_at: "2026-12-13T10:00:00Z",
      };
      messages.push(message);
      return route.fulfill({ json: message });
    }
    return route.fulfill({ json: messages });
  });
  await page.goto("/messages");
  await expect(
    page.getByText("Начните разговор", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText("Отдельно от ИИ-чата", { exact: true }),
  ).toHaveCount(0);
  await expect(page.getByText(/не передаётся ИИ/)).toHaveCount(0);
  const body = await page.locator(".conversation-body").boundingBox();
  const empty = await page
    .locator(".conversation-body .empty-state")
    .boundingBox();
  expect(body && empty).toBeTruthy();
  expect(
    Math.abs(body!.x + body!.width / 2 - (empty!.x + empty!.width / 2)),
  ).toBeLessThan(3);
  expect(
    Math.abs(body!.y + body!.height / 2 - (empty!.y + empty!.height / 2)),
  ).toBeLessThan(3);
  await page.screenshot({
    path: "test-results/messages-empty.png",
    fullPage: true,
  });
  const input = page.getByRole("textbox", { name: "Текст сообщения" });
  await input.fill("Первая строка");
  await input.press("Shift+Enter");
  await input.pressSequentially("Вторая строка");
  await expect(input).toHaveValue("Первая строка\nВторая строка");
  expect(messages).toHaveLength(0);
  await input.press("Enter");
  await expect(input).toHaveValue("");
  expect(messages).toHaveLength(1);
  expect(messages[0].text).toBe("Первая строка\nВторая строка");
});

test("раздел ИИ показывает режим сервера и отправляет контекстный вопрос с источником", async ({
  page,
}) => {
  const mock = await mockApi(page);
  await page.route("**/healthz", (route) =>
    route.fulfill({ json: { status: "ok", assistant: "gigachat" } }),
  );
  const turns: Schema<"Turns"> = [];
  await page.route("**/api/v1/tasks/*/stages/*/chat*", async (route) => {
    if (route.request().method() === "POST") {
      expect(route.request().url()).toContain(
        `/tasks/${mock.id}/stages/custom-stage/chat`,
      );
      expect(route.request().headers()["x-csrf-protection"]).toBe("1");
      const { question, document_id } = route.request().postDataJSON();
      const turn: Schema<"Turn"> = {
        id: turns.length + 1,
        task_version: 1,
        question,
        document_id,
        answer: "Проверьте материал по чертежу.",
        mode: "gigachat",
        sources: [
          {
            id: "drawing",
            reference: "Чертёж, лист 1",
            text: "Требование к материалу",
          },
        ],
        created_at: "2026-12-13T10:00:00Z",
      };
      turns.push(turn);
      return route.fulfill({ json: turn });
    }
    return route.fulfill({ json: turns });
  });
  await page.goto("/assistant");
  await expect(
    page.getByText("GigaChat подключён", { exact: true }),
  ).toBeVisible();
  await page.getByRole("combobox", { name: "Контекст вопроса" }).click();
  await page
    .getByRole("option", { name: "Чертёж, лист 1", exact: true })
    .click();
  const input = page.getByRole("textbox", { name: "Вопрос помощнику" });
  await input.fill("Как проверить материал?");
  await input.press("Shift+Enter");
  await input.pressSequentially("Где источник?");
  expect(turns).toHaveLength(0);
  await input.press("Enter");
  await expect(
    page.getByText("Проверьте материал по чертежу.", { exact: true }),
  ).toBeVisible();
  expect(turns[0].document_id).toBe("drawing");
  expect(turns[0].question).toBe("Как проверить материал?\nГде источник?");
  await page.locator("summary").filter({ hasText: "Чертёж, лист 1" }).click();
  await expect(
    page.getByText("Требование к материалу", { exact: true }),
  ).toBeVisible();
  await page.screenshot({ path: "test-results/assistant.png", fullPage: true });
});

test("локальный режим не выдаёт правила за подключённую модель", async ({
  page,
}) => {
  await mockApi(page);
  await page.route("**/healthz", (route) =>
    route.fulfill({ json: { status: "ok", assistant: "rules" } }),
  );
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/assistant");
  await expect(
    page.getByText("Локальный режим", { exact: true }),
  ).toBeVisible();
  await expect(page.getByRole("status")).toContainText(
    "по встроенным правилам",
  );
  await expect(
    page.getByRole("textbox", { name: "Вопрос помощнику" }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
});
