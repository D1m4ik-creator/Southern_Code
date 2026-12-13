import { expect, test } from "@playwright/test";
import { mockApi } from "./api";

test("цвета и бегунок проходят промежуточные состояния при смене темы", async ({
  page,
}) => {
  await mockApi(page);
  await page.addInitScript(() => localStorage.setItem("theme", "light"));
  await page.goto("/tasks");
  await expect(page.locator("html")).toHaveCSS(
    "background-color",
    "rgb(243, 247, 245)",
  );
  const thumb = page.locator(".sidebar .theme-control__thumb");
  await expect(thumb).toHaveCSS("transform", "none");
  await page.getByRole("button", { name: "Сменить тему", exact: true }).click();
  const frames = await page.evaluate(async () => {
    const start = performance.now();
    const samples: { background: string; offset: number }[] = [];
    await new Promise<void>((resolve) => {
      const frame = () => {
        const root = getComputedStyle(document.documentElement);
        const thumb = getComputedStyle(
          document.querySelector(".sidebar .theme-control__thumb")!,
        );
        samples.push({
          background: root.backgroundColor,
          offset: new DOMMatrixReadOnly(thumb.transform).m41,
        });
        if (performance.now() - start >= 650) resolve();
        else requestAnimationFrame(frame);
      };
      frame();
    });
    return samples;
  });
  expect(
    frames.some(
      (frame) =>
        frame.background !== "rgb(243, 247, 245)" &&
        frame.background !== "rgb(17, 18, 20)",
    ),
  ).toBe(true);
  expect(frames.some((frame) => frame.offset > 0 && frame.offset < 22)).toBe(
    true,
  );
  await expect(page.locator("html")).toHaveCSS(
    "background-color",
    "rgb(17, 18, 20)",
  );
  await expect(thumb).toHaveCSS("transform", "matrix(1, 0, 0, 1, 22, 0)");
  await page.getByRole("button", { name: "Сменить тему", exact: true }).click();
  await expect(page.locator("html")).toHaveCSS(
    "background-color",
    "rgb(243, 247, 245)",
  );
  await expect(thumb).toHaveCSS("transform", "none");
});

test("уменьшенное движение отключает плавную смену палитры и бегунка", async ({
  page,
}) => {
  await mockApi(page);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.addInitScript(() => localStorage.setItem("theme", "light"));
  await page.goto("/tasks");
  await page.getByRole("button", { name: "Сменить тему", exact: true }).click();
  await expect(page.locator("html")).toHaveCSS(
    "background-color",
    "rgb(17, 18, 20)",
  );
  const durations = await page
    .locator(".sidebar .theme-control__thumb")
    .evaluate((element) =>
      getComputedStyle(element)
        .transitionDuration.split(",")
        .map((value) => parseFloat(value)),
    );
  expect(durations.every((duration) => duration <= 0.001)).toBe(true);
});
