import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";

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
  ...[
    ["shared", ["entities", "features", "widgets", "views", "app"]],
    ["entities", ["features", "widgets", "views", "app"]],
    ["features", ["widgets", "views", "app"]],
    ["widgets", ["views", "app"]],
  ].map(([layer, forbidden]) => ({
    files: [`src/${layer}/**/*.{ts,tsx}`],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          patterns: forbidden.map((name) => ({
            group: [`@/${name}`, `@/${name}/**`],
            message: "FSD: импортировать можно только нижележащие слои.",
          })),
        },
      ],
    },
  })),
]);
