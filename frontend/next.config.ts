import type { NextConfig } from "next";

const backend = (process.env.BACKEND_URL ?? "http://127.0.0.1:18080").replace(
  /\/$/,
  "",
);
const config: NextConfig = {
  devIndicators: false,
  experimental: { proxyTimeout: 125_000 },
  output: "standalone",
  poweredByHeader: false,
  async rewrites() {
    return [
      { source: "/api/v1/:path*", destination: `${backend}/api/v1/:path*` },
      { source: "/healthz", destination: `${backend}/healthz` },
    ];
  },
};
export default config;
