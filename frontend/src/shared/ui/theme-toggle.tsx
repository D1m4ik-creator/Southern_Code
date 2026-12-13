"use client";
import { useTheme } from "next-themes";
import { Moon, Sun } from "lucide-react";
import { revealTheme } from "@/shared/lib/reveal-theme";

export function ThemeToggle({ compact = false }: { compact?: boolean }) {
  const { resolvedTheme, setTheme } = useTheme();
  return (
    <button
      type="button"
      className={`theme-control ${compact ? "theme-control--compact" : ""}`}
      aria-label="Сменить тему"
      onClick={(event) =>
        void revealTheme(
          setTheme,
          resolvedTheme === "dark" ? "light" : "dark",
          event.currentTarget,
        )
      }
    >
      <span className="theme-control__track" aria-hidden="true">
        <Moon className="theme-control__moon" size={12} />
        <Sun className="theme-control__sun" size={12} />
        <span className="theme-control__thumb" />
      </span>
      {!compact && <span>Сменить тему</span>}
    </button>
  );
}
