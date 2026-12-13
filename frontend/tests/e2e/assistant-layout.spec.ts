import { expect, test } from "@playwright/test";
import { makeTask, mockApi } from "./api";

test("поле ввода агента видно без прокрутки страницы наставника", async ({
  page,
}) => {
  const task = makeTask();
  await mockApi(page, { task, role: "mentor" });
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`/tasks/${task.id}`);
  const panel = page.locator(".workspace-right .assistant-panel");
  await expect(panel).toBeVisible();
  await panel.getByRole("combobox", { name: "Контекст вопроса" }).click();
  await page.getByRole("option").last().click();
  await panel
    .getByRole("textbox")
    .fill("Как обосновать выбор оборудования? ".repeat(12));
  for (const height of [900, 768, 650]) {
    await page.setViewportSize({ width: 1440, height });
    await expect
      .poll(async () => {
        const bounds = await panel.boundingBox();
        return bounds ? Math.round(bounds.y + bounds.height) : Infinity;
      })
      .toBeLessThanOrEqual(height - 14);
    const input = panel.getByRole("textbox");
    await expect(input).toBeInViewport({ ratio: 1 });
    await expect(panel.locator(".prompt-bar__send")).toBeInViewport({
      ratio: 1,
    });
    expect(await page.evaluate(() => window.scrollY)).toBe(0);
    const balance = await panel.evaluate((element) => {
      const history = element.querySelector(".chat-messages")!;
      return history.clientHeight / element.clientHeight;
    });
    expect(balance).toBeGreaterThan(0.4);
  }
  await page.screenshot({ path: "test-results/assistant-viewport.png" });
  await page.locator(".workspace-grid > :nth-child(2)").evaluate((element) => {
    (element as HTMLElement).style.minHeight = "1800px";
  });
  await page.evaluate(() => window.scrollTo(0, 700));
  await expect(panel.getByRole("textbox")).toBeInViewport({ ratio: 1 });
  await expect(panel.locator(".prompt-bar__send")).toBeInViewport({ ratio: 1 });
});

test("мобильный чат прокручивает историю внутри окна, сохраняя поле ввода", async ({
  page,
}) => {
  const task = makeTask();
  await mockApi(page, { task });
  await page.setViewportSize({ width: 390, height: 700 });
  await page.goto(`/tasks/${task.id}`);
  await page.getByRole("button", { name: "Помощник", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("textbox")).toBeInViewport({ ratio: 1 });
  await expect(dialog.locator(".prompt-bar__send")).toBeInViewport({
    ratio: 1,
  });
  expect(
    await dialog.evaluate(
      (element) => element.scrollHeight - element.clientHeight,
    ),
  ).toBeLessThanOrEqual(1);
});

test("длинное название документа не растягивает узкую панель агента", async ({
  page,
}) => {
  const task = makeTask();
  const source =
    "Техническое задание, исходные данные и требования к изготовлению детали — подробное описание";
  task.context.sources[0].reference = source;
  await mockApi(page, { task });
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.addInitScript(() => localStorage.setItem("theme", "dark"));
  await page.goto(`/tasks/${task.id}`);
  const panel = page.locator(".workspace-right .assistant-panel");
  await expect(panel).toBeVisible();
  await panel.getByRole("combobox", { name: "Контекст вопроса" }).click();
  await page.getByRole("option", { name: source, exact: true }).click();
  const bounds = await panel.boundingBox();
  for (const selector of [".prompt-bar", "textarea", ".prompt-bar__send"]) {
    const element = await panel
      .locator(`.chat-composer ${selector}`)
      .boundingBox();
    expect(element).not.toBeNull();
    expect(element!.x).toBeGreaterThanOrEqual(bounds!.x + 12);
    expect(element!.x + element!.width).toBeLessThanOrEqual(
      bounds!.x + bounds!.width - 12,
    );
  }
  const value = panel.locator(".prompt-bar__chip-name");
  await expect(value).toHaveCSS("text-overflow", "ellipsis");
  expect(
    await value.evaluate(
      (element) => element.scrollWidth > element.clientWidth,
    ),
  ).toBe(true);
  await expect(page.locator("html")).toHaveCSS("scrollbar-width", "thin");
  expect(
    await page.evaluate(
      () =>
        getComputedStyle(document.documentElement, "::-webkit-scrollbar-button")
          .display,
    ),
  ).toBe("none");
  await page.screenshot({
    path: "test-results/assistant-narrow.png",
    fullPage: true,
  });
});
