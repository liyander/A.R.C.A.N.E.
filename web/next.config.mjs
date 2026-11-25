import { fileURLToPath } from "node:url";

// Static export: `NEXT_EXPORT=1 next build` emits a purely static directory to web/out that can be dropped
// into an nginx web root. Development (next dev) leaves it unset to keep the /api proxy and hot reload.
const isExport = process.env.NEXT_EXPORT === "1";

/** @type {import('next').NextConfig} */
const nextConfig = {
  // Keep a parent directory's lockfile from affecting root inference and asset path generation.
  turbopack: { root: fileURLToPath(new URL(".", import.meta.url)) },
  reactCompiler: true,
  // Hide the Next.js dev-mode badge.
  devIndicators: false,
  // Allow LAN IPs to access dev assets (HMR); add or remove as needed.
  // In dev, allow any IPv4 origin to access /_next/* and HMR (unaffected by LAN IP changes).
  // Note: Next forbids a bare "*" for security, so use segment wildcards; "*.*.*.*" matches any IPv4.
  allowedDevOrigins: ["*.*.*.*"],
  compiler: {
    removeConsole: process.env.NODE_ENV === "production",
  },
  ...(isExport
    ? {
        // Pure static export: no Node runtime; images are not optimized; each route emits <route>/index.html.
        output: "export",
        images: { unoptimized: true },
        trailingSlash: true,
      }
    : {
        // The /api rewrite proxy cuts requests off at 30s by default, which races the backend's own
        // LLM timeouts (e.g. "Test connection" against a slow hosted model) and surfaces as a bare
        // browser "NetworkError" instead of the backend's real error. Let the backend decide.
        experimental: { proxyTimeout: 10 * 60 * 1000 },
        async rewrites() {
          const backend = process.env.AUTOPENTEST_API ?? "http://localhost:2705";
          return [{ source: "/api/:path*", destination: `${backend}/api/:path*` }];
        },
      }),
};

export default nextConfig;
