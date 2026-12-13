import { expect, test } from "@playwright/test";
import { makeTask, mockApi } from "./api";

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
  for (const selector of [
    ".select-trigger",
    "textarea",
    ".chat-composer-actions",
    ".chat-privacy",
  ]) {
    const element = await panel
      .locator(`.chat-composer ${selector}`)
      .boundingBox();
    expect(element).not.toBeNull();
    expect(element!.x).toBeGreaterThanOrEqual(bounds!.x + 12);
    expect(element!.x + element!.width).toBeLessThanOrEqual(
      bounds!.x + bounds!.width - 12,
    );
  }
  const value = panel.locator(".select-value");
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
