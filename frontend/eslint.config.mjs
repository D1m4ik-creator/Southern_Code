import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";
import { boundaries } from "./scripts/fsd-boundaries.mjs";

export default defineConfig([
  ...nextVitals,
  ...nextTs,
  globalIgnores([
    ".next/**",
    "public/pdf.worker.min.mjs",
    "src/shared/api/schema.d.ts",
    "playwright-report/**",
    "test-results/**",
  ]),
  {
    files: ["{app,src}/**/*.{js,jsx,ts,tsx,mjs,cjs,mts,cts}"],
    plugins: { fsd: { rules: { boundaries } } },
    rules: { "fsd/boundaries": "error" },
  },
]);
