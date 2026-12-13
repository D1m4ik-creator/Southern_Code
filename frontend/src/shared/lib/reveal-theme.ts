"use client";
import { flushSync } from "react-dom";

let revealing = false;

export async function revealTheme(
  setTheme: (theme: string) => void,
  theme: string,
  origin: HTMLElement,
) {
  if (revealing) return;
  if (
    !document.startViewTransition ||
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
  ) {
    setTheme(theme);
    return;
  }
  const bounds = origin.getBoundingClientRect();
  const x = bounds.left + bounds.width / 2;
  const y = bounds.top + bounds.height / 2;
  const radius = Math.hypot(
    Math.max(x, innerWidth - x),
    Math.max(y, innerHeight - y),
  );
  const root = document.documentElement;
  revealing = true;
  root.dataset.themeReveal = "true";
  let transition: ViewTransition | undefined;
  try {
    transition = document.startViewTransition(() => {
      flushSync(() => setTheme(theme));
    });
    await transition.ready;
    await root.animate(
      {
        clipPath: [
          `circle(0px at ${x}px ${y}px)`,
          `circle(${radius}px at ${x}px ${y}px)`,
        ],
      },
      {
        duration: 600,
        easing: "cubic-bezier(0.22, 1, 0.36, 1)",
        pseudoElement: "::view-transition-new(root)",
      },
    ).finished;
    await transition.finished;
  } catch {
    transition?.skipTransition();
    setTheme(theme);
  } finally {
    delete root.dataset.themeReveal;
    revealing = false;
  }
}
