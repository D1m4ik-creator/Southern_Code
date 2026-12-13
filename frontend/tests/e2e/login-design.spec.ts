import { expect, test } from "@playwright/test";
import { mockApi } from "./api";

test("без WebGL остаётся фон и работающий вход", async ({ page }) => {
  await mockApi(page, { authenticated: false });
  await page.addInitScript(`
    const original = HTMLCanvasElement.prototype.getContext;
    HTMLCanvasElement.prototype.getContext = function(type, ...args) {
      if (type === 'webgl' || type === 'webgl2' || type === 'experimental-webgl') return null;
      return original.call(this, type, ...args);
    };
  `);
  await page.goto("/login");
  await expect(
    page.getByRole("heading", { name: "С возвращением", exact: true }),
  ).toBeVisible();
  await expect(page.locator(".auth-visual canvas")).toHaveCount(0);
  await page.getByLabel("Логин", { exact: true }).fill("trainee");
  await page.getByLabel("Пароль", { exact: true }).fill("example-password");
  await page.getByRole("button", { name: "Войти", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Мои задания", exact: true }),
  ).toBeVisible();
});

test("перенесённый экран: анимация не перезапускается при вводе, тема и пароль доступны", async ({
  page,
}) => {
  await mockApi(page, { authenticated: false });
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/login");
  await expect(page.locator(".auth-visual canvas")).toBeVisible();
  await page
    .locator("canvas")
    .evaluate((canvas) => canvas.setAttribute("data-instance", "original"));
  await page.getByLabel("Логин", { exact: true }).fill("trainee");
  await page.getByLabel("Пароль", { exact: true }).fill("example-password");
  await expect(page.locator("canvas")).toHaveAttribute(
    "data-instance",
    "original",
  );
  await page
    .getByRole("button", { name: "Показать пароль", exact: true })
    .click();
  await expect(page.getByLabel("Пароль", { exact: true })).toHaveAttribute(
    "type",
    "text",
  );
  await page
    .getByRole("button", { name: "Скрыть пароль", exact: true })
    .click();
  await expect(page.getByLabel("Пароль", { exact: true })).toHaveAttribute(
    "type",
    "password",
  );
  await page.screenshot({
    path: "test-results/login-light.png",
    fullPage: true,
  });
  await page.getByRole("button", { name: "Сменить тему", exact: true }).click();
  await expect(page.locator("html")).toHaveClass(/dark/);
  await page.screenshot({
    path: "test-results/login-dark.png",
    fullPage: true,
  });
});

test("вход на телефоне уважает уменьшение движения и не выходит за экран", async ({
  page,
}) => {
  await mockApi(page, { authenticated: false });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/login");
  await expect(
    page.getByRole("button", { name: "Войти", exact: true }),
  ).toBeVisible();
  await expect(page.locator(".auth-card")).toHaveCSS("animation-name", "none");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: "test-results/login-mobile.png",
    fullPage: true,
  });
});
