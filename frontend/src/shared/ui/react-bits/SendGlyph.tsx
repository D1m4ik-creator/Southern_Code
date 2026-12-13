"use client";
// Arrow morph adapted from React Bits Prompt Bar; see THIRD_PARTY_NOTICES.md.
import { useEffect, useRef, useState } from "react";
import {
  animate,
  useMotionValue,
  useMotionValueEvent,
  useReducedMotion,
} from "motion/react";
const ARROW = [
  12, 4.5, 18.5, 11, 14.25, 11, 14.25, 19.5, 9.75, 19.5, 9.75, 11, 5.5, 11,
];
const SQUARE = [12, 6, 18, 6, 18, 12, 18, 18, 6, 18, 6, 12, 6, 6];
const pathAt = (t: number) => {
  let d = "";
  for (let i = 0; i < ARROW.length; i += 2)
    d += `${i ? "L" : "M"}${(ARROW[i] + (SQUARE[i] - ARROW[i]) * t).toFixed(2)} ${(ARROW[i + 1] + (SQUARE[i + 1] - ARROW[i + 1]) * t).toFixed(2)} `;
  return `${d}Z`;
};
export function SendGlyph({ busy }: { busy: boolean }) {
  const reduce = useReducedMotion(),
    value = useMotionValue(busy ? 1 : 0);
  const path = useRef<SVGPathElement>(null),
    svg = useRef<SVGSVGElement>(null),
    direction = useRef(1);
  const [initialPath] = useState(() => pathAt(busy ? 1 : 0));
  useEffect(() => {
    direction.current = busy ? 1 : -1;
    const controls = animate(value, busy ? 1 : 0, {
      duration: reduce ? 0 : 0.24,
      ease: [0.77, 0, 0.175, 1],
    });
    return () => controls.stop();
  }, [busy, reduce, value]);
  useMotionValueEvent(value, "change", (t) => {
    path.current?.setAttribute("d", pathAt(t));
    const goo = reduce ? 0 : Math.sin(t * Math.PI);
    const scale = 1 - 0.12 * goo;
    if (svg.current)
      svg.current.style.transform = goo
        ? `rotate(${direction.current * 8 * goo}deg) scale(${scale}, ${1 / scale})`
        : "";
  });
  return (
    <svg
      ref={svg}
      className="prompt-bar__glyph"
      viewBox="0 0 24 24"
      aria-hidden="true"
      fill="currentColor"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinejoin="round"
    >
      <path ref={path} d={initialPath} />
    </svg>
  );
}
