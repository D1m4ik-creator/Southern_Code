"use client";
// Adapted from React Bits Call Chip; see THIRD_PARTY_NOTICES.md.
import { useEffect, useRef, type CSSProperties } from "react";
import { Check, FileText, RotateCcw } from "lucide-react";
import "./CallChip.css";

export type CallChipStatus = "idle" | "running" | "done" | "error";
export default function CallChip({
  name,
  argument = "",
  status,
  showTimer = false,
}: {
  name: string;
  argument?: string;
  status: CallChipStatus;
  showTimer?: boolean;
}) {
  const root = useRef<HTMLSpanElement>(null),
    fill = useRef<HTMLSpanElement>(null),
    timer = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    const element = fill.current;
    if (!element) return;
    let frame = 0;
    let shake: Animation | undefined;
    if (status === "running") {
      element.style.transition = "none";
      element.style.transform = "scaleX(0)";
      void element.getBoundingClientRect();
      element.style.transition = "";
      frame = requestAnimationFrame(() => {
        element.style.transform = "scaleX(.9)";
      });
    } else if (status === "done") element.style.transform = "scaleX(1)";
    else if (status === "idle") element.style.transform = "scaleX(0)";
    else if (!window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      shake = root.current?.animate(
        [0, -1, 1, -0.66, 0.66, -0.33, 0].map((step) => ({
          transform: `translateX(${step * 4}px)`,
        })),
        { duration: 450, easing: "cubic-bezier(.77, 0, .175, 1)" },
      );
    }
    return () => {
      cancelAnimationFrame(frame);
      shake?.cancel();
    };
  }, [status]);
  useEffect(() => {
    if (status !== "running" || !showTimer) return;
    const start = performance.now();
    const paint = () => {
      if (timer.current)
        timer.current.textContent = `${((performance.now() - start) / 1000).toFixed(1)} с`;
    };
    paint();
    const interval = setInterval(paint, 100);
    return () => {
      clearInterval(interval);
      paint();
    };
  }, [status, showTimer]);
  const glyph =
    status === "done" ? "check" : status === "error" ? "retry" : "tool";
  return (
    <span
      ref={root}
      role="status"
      aria-busy={status === "running" || undefined}
      data-status={status}
      data-mounted=""
      className="call-chip"
      style={
        {
          "--cc-size": "30px",
          "--cc-font": "11px",
          "--cc-pad": "10px",
          "--cc-gap": "7px",
          "--cc-radius": "9px",
          "--cc-surface": "var(--panel)",
          "--cc-progress": "var(--accent)",
          "--cc-done": "var(--accent)",
          "--cc-error": "var(--danger)",
        } as CSSProperties
      }
    >
      <span ref={fill} className="call-chip__fill" aria-hidden="true" />
      <span className="call-chip__slot" aria-hidden="true">
        <span
          className="call-chip__glyph"
          data-state={glyph === "tool" ? "in" : "out"}
        >
          <FileText size={13} />
        </span>
        <span
          className="call-chip__glyph"
          data-state={glyph === "check" ? "in" : "out"}
        >
          <Check size={13} />
        </span>
        <span
          className="call-chip__glyph"
          data-state={glyph === "retry" ? "in" : "out"}
        >
          <RotateCcw size={13} />
        </span>
      </span>
      <span className="call-chip__name">{name}</span>
      {argument && <span className="call-chip__arg">{argument}</span>}
      {showTimer && (
        <span ref={timer} className="call-chip__timer" aria-hidden="true">
          0.0 с
        </span>
      )}
      <span className="call-chip__sr">
        {status === "done"
          ? "Готово"
          : status === "error"
            ? "Ошибка"
            : status === "running"
              ? "Выполняется"
              : "Ожидает"}
      </span>
    </span>
  );
}
