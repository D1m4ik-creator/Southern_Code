import { expect, test } from "@playwright/test";
import { mockApi } from "./api";

type RevealCapture = {
  clips: string[];
  duration: number;
  animation: Animation;
};
declare global {
  interface Window {
    themeReveals: RevealCapture[];
  }
}
type RevealWindow = Window;

test("новая тема раскрывается кругом из переключателя в обоих направлениях", async ({
  page,
}) => {
  await mockApi(page);
  await page.addInitScript(() => {
    localStorage.setItem("theme", "light");
    const store = window as RevealWindow;
    store.themeReveals = [];
    const original = Element.prototype.animate;
    Element.prototype.animate = function (frames, options) {
      const animation = original.call(this, frames, options);
      if (
        typeof options === "object" &&
        options.pseudoElement === "::view-transition-new(root)"
      ) {
        animation.pause();
        store.themeReveals.push({
          clips: (frames as { clipPath: string[] }).clipPath,
          duration: Number(options.duration),
          animation,
        });
      }
      return animation;
    };
  });
  await page.goto("/tasks");
  const toggle = page.getByRole("button", {
    name: "Сменить тему",
    exact: true,
  });
  const bounds = await toggle.boundingBox();
  const origin = `${bounds!.x + bounds!.width / 2}px ${bounds!.y + bounds!.height / 2}px`;
  await toggle.click();
  await expect
    .poll(() =>
      page.evaluate(() => (window as RevealWindow).themeReveals.length),
    )
    .toBe(1);
  const capture = await page.evaluate(() => {
    const reveal = (window as RevealWindow).themeReveals[0];
    reveal.animation.currentTime = 180;
    return { clips: reveal.clips, duration: reveal.duration };
  });
  expect(capture.clips[0]).toBe(`circle(0px at ${origin})`);
  expect(capture.clips[1]).toContain(`at ${origin}`);
  expect(capture.duration).toBe(600);
  await page.screenshot({
    path: "test-results/theme-reveal.png",
    animations: "allow",
  });
  await page.evaluate(() =>
    (window as RevealWindow).themeReveals[0].animation.finish(),
  );
  await expect(page.locator("html")).not.toHaveAttribute("data-theme-reveal");
  await expect(page.locator("html")).toHaveClass(/dark/);
  await toggle.click();
  await expect
    .poll(() =>
      page.evaluate(() => (window as RevealWindow).themeReveals.length),
    )
    .toBe(2);
  await page.evaluate(() =>
    (window as RevealWindow).themeReveals[1].animation.finish(),
  );
  await expect(page.locator("html")).not.toHaveAttribute("data-theme-reveal");
  await expect(page.locator("html")).toHaveClass(/light/);
});

test("уменьшенное движение отключает круговое раскрытие", async ({ page }) => {
  await mockApi(page);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.addInitScript(() => localStorage.setItem("theme", "light"));
  await page.goto("/tasks");
  await page.getByRole("button", { name: "Сменить тему", exact: true }).click();
  await expect(page.locator("html")).toHaveClass(/dark/);
  await expect(page.locator("html")).not.toHaveAttribute("data-theme-reveal");
});

test("без View Transitions переключение темы остаётся доступным", async ({
  page,
}) => {
  await mockApi(page);
  await page.addInitScript(() => {
    localStorage.setItem("theme", "light");
    Object.defineProperty(document, "startViewTransition", {
      value: undefined,
    });
  });
  await page.goto("/tasks");
  await page.getByRole("button", { name: "Сменить тему", exact: true }).click();
  await expect(page.locator("html")).toHaveClass(/dark/);
  await expect(page.locator("html")).not.toHaveAttribute("data-theme-reveal");
});
