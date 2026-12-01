// Serves the built SPA for e2e: one `vite build` per run, then one static
// server per backend (the main one and the global-settings one), each
// proxying /api and /images to its backend. Replaces two Vite dev servers:
// those compiled every route on its first visit, which under load took
// seconds (blank pages, timeouts) and cost each spec a cold start.
// Usage: bun e2e/serve-spa.ts <outDir> <port>=<apiPort> [<port>=<apiPort> ...]
import { join } from "node:path"

const [outDir, ...pairs] = process.argv.slice(2)
if (!outDir || pairs.length === 0) {
  console.error("usage: serve-spa.ts <outDir> <port>=<apiPort>...")
  process.exit(2)
}

const build = Bun.spawnSync(
  [
    "bunx",
    "vite",
    "build",
    "--outDir",
    outDir,
    "--emptyOutDir",
    "--logLevel",
    "warn",
  ],
  { cwd: join(import.meta.dir, ".."), stdout: "inherit", stderr: "inherit" }
)
if (build.exitCode !== 0) process.exit(build.exitCode ?? 1)

const index = Bun.file(join(outDir, "index.html"))

for (const pair of pairs) {
  const [port, apiPort] = pair.split("=").map(Number)
  const api = `http://localhost:${apiPort}`
  Bun.serve({
    port,
    idleTimeout: 0, // the assistant streams (SSE) for longer than the default 10 s
    async fetch(req) {
      const url = new URL(req.url)
      if (
        url.pathname.startsWith("/api/") ||
        url.pathname.startsWith("/images/")
      ) {
        return fetch(api + url.pathname + url.search, {
          method: req.method,
          headers: req.headers,
          body: req.body,
          redirect: "manual",
          // @ts-expect-error Bun: stream the request body through
          duplex: "half",
        })
      }
      const file = Bun.file(join(outDir, url.pathname))
      if (url.pathname !== "/" && (await file.exists()))
        return new Response(file)
      return new Response(index, {
        headers: { "content-type": "text/html; charset=utf-8" },
      })
    },
  })
}
