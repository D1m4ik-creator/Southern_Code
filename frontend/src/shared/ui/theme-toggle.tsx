"use client";
import { useTheme } from "next-themes";
import { Moon, Sun } from "lucide-react";

export function ThemeToggle({ compact = false }: { compact?: boolean }) {
  const { resolvedTheme, setTheme } = useTheme();
  return (
    <button
      type="button"
      className={`theme-control ${compact ? "theme-control--compact" : ""}`}
      aria-label="Сменить тему"
      onClick={() => setTheme(resolvedTheme === "dark" ? "light" : "dark")}
    >
      <span className="theme-control__track" aria-hidden="true">
        <span className="theme-control__thumb">
          <Sun className="theme-control__sun" size={14} />
          <Moon className="theme-control__moon" size={14} />
        </span>
      </span>
      {!compact && <span>Сменить тему</span>}
    </button>
  );
}
