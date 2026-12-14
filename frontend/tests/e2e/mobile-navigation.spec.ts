import { expect, test } from "@playwright/test";
import { mockApi } from "./api";

test("основные рабочие страницы не выходят за ширину телефона и планшета", async ({
  page,
}) => {
  const mock = await mockApi(page, { role: "mentor" });
  await page.route("**/healthz", (route) =>
    route.fulfill({ json: { status: "ok", assistant: "gigachat" } }),
  );
  for (const width of [320, 768]) {
    await page.setViewportSize({ width, height: 844 });
    for (const route of [
      "/tasks",
      `/tasks/${mock.id}`,
      "/messages",
      "/assistant",
      "/settings",
    ]) {
      await page.goto(route);
      await expect(page.locator("main h1")).toBeVisible();
      await expect(page.locator("main .lattice-loader")).toHaveCount(0);
      const overflowing = await page.evaluate(() =>
        Array.from(document.querySelectorAll("main, main *"))
          .filter((element) => {
            const bounds = element.getBoundingClientRect();
            return (
              !element.closest(".table-scroll") &&
              bounds.width > 0 &&
              bounds.right > document.documentElement.clientWidth + 1 &&
              getComputedStyle(element).position !== "absolute"
            );
          })
          .map((element) => element.tagName + "." + element.className)
          .slice(0, 8),
      );
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth),
        `${route}, width ${width}: ${overflowing.join(", ")}`,
      ).toBeLessThanOrEqual(width);
    }
  }
});

for (const viewport of [
  { width: 320, height: 568 },
  { width: 390, height: 844 },
  { width: 600, height: 740 },
  { width: 780, height: 390 },
]) {
  test(`боковое меню целиком в экране ${viewport.width}×${viewport.height}`, async ({
    page,
  }) => {
    await mockApi(page, { role: "mentor" });
    await page.setViewportSize(viewport);
    await page.addInitScript(() => localStorage.setItem("theme", "dark"));
    await page.goto("/tasks");
    const trigger = page.locator(
      ".mobile-topbar button[aria-label='Открыть меню']",
    );
    await trigger.click();
    const drawer = page.getByRole("dialog", { name: "Навигация" });
    await expect(drawer).toBeVisible();
    await expect(trigger).toHaveAttribute("aria-expanded", "true");
    await expect(drawer).toHaveCSS("animation-name", "navigation-enter");
    await expect
      .poll(async () => Math.round((await drawer.boundingBox())!.x))
      .toBe(0);
    const bounds = (await drawer.boundingBox())!;
    expect(bounds.width).toBeLessThanOrEqual(viewport.width);
    expect(bounds.y).toBe(0);
    expect(Math.round(bounds.height)).toBe(viewport.height);
    const close = drawer.getByRole("button", { name: "Закрыть", exact: true });
    await expect(close).toBeInViewport({ ratio: 1 });
    await drawer
      .getByRole("button", { name: "Выйти", exact: true })
      .scrollIntoViewIfNeeded();
    await expect(
      drawer.getByRole("button", { name: "Выйти", exact: true }),
    ).toBeInViewport({ ratio: 1 });
    await expect(close).toBeInViewport({ ratio: 1 });
    expect(
      await drawer.evaluate(
        (element) => element.scrollWidth <= element.clientWidth,
      ),
    ).toBe(true);
    if (viewport.width === 390)
      await page.screenshot({ path: "test-results/mobile-drawer.png" });
    await close.click();
    await expect(drawer).not.toBeVisible();
    await trigger.click();
    await drawer.getByRole("link", { name: "Настройки", exact: true }).click();
    await expect(page).toHaveURL(/\/settings$/);
    await expect(drawer).not.toBeVisible();
    await trigger.click();
    await page.keyboard.press("Escape");
    await expect(drawer).not.toBeVisible();
    await trigger.click();
    await page.setViewportSize({ width: 1024, height: 768 });
    await expect(drawer).not.toBeVisible();
    await expect(page.locator(".sidebar")).toBeVisible();
  });
}
