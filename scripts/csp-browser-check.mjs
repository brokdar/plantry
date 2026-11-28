// Loads routes of a running Plantry in headless Chromium and fails on any
// Content-Security-Policy violation. Used by scripts/deploy-smoke.sh against
// the real image, because e2e runs on the Vite dev server, which sends no CSP.
//
//   node scripts/csp-browser-check.mjs http://127.0.0.1:PORT
//
// Exit 0 = clean, 1 = violation or page error, 3 = no browser available (the
// caller treats that as "skipped").
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import path from 'node:path'

const base = process.argv[2]
if (!base) {
  console.error('usage: csp-browser-check.mjs BASE_URL')
  process.exit(2)
}
const frontend = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'frontend')
let chromium
try {
  ;({ chromium } = createRequire(path.join(frontend, 'package.json'))('playwright-core'))
} catch {
  console.log('playwright-core not installed')
  process.exit(3)
}
let browser
try {
  browser = await chromium.launch()
} catch (e) {
  console.log(`no Chromium: ${String(e).split('\n')[0]}`)
  process.exit(3)
}

// zxing-wasm release the scanner fetches its .wasm from; read from the lockfile.
const lock = await import('node:fs').then((fs) => fs.readFileSync(path.join(frontend, 'bun.lock'), 'utf8'))
const zxing = /"zxing-wasm": \["zxing-wasm@([^"]+)"/.exec(lock)?.[1]

const routes = ['/', '/setup', '/plan', '/recipes', '/recipes/ingredients/new', '/settings', '/some/missing/route']
const problems = []
const page = await browser.newPage()
await page.addInitScript(() => {
  window.__csp = []
  document.addEventListener('securitypolicyviolation', (e) =>
    window.__csp.push(`${e.violatedDirective} blocked ${e.blockedURI} in ${e.sourceFile}`),
  )
})
page.on('console', (m) => {
  if (/Content Security Policy/i.test(m.text())) problems.push(`console: ${m.text()}`)
})
page.on('pageerror', (e) => problems.push(`pageerror: ${e.message}`))

for (const r of routes) {
  await page.goto(base + r, { waitUntil: 'networkidle' })
  const root = await page.locator('#root > *').count()
  if (root === 0) problems.push(`${r}: nothing rendered`)
  for (const v of await page.evaluate(() => window.__csp)) problems.push(`${r}: ${v}`)
  console.log(`  ${r}: ${root > 0 ? 'rendered' : 'EMPTY'}`)
}

// The barcode scanner's wasm download (opening the scanner needs a camera):
// the same fetch + compile it makes, from the page's own origin.
if (zxing) {
  await page.goto(base + '/', { waitUntil: 'networkidle' })
  const res = await page.evaluate(async (v) => {
    try {
      await WebAssembly.compileStreaming(
        fetch(`https://fastly.jsdelivr.net/npm/zxing-wasm@${v}/dist/reader/zxing_reader.wasm`),
      )
      return { ok: true, csp: window.__csp }
    } catch (e) {
      return { ok: false, err: String(e), csp: window.__csp }
    }
  }, zxing)
  for (const v of res.csp) problems.push(`scanner wasm: ${v}`)
  console.log(`  zxing-wasm@${zxing}: ${res.ok ? 'compiled' : `not compiled without CSP violation (${res.err})`}`)
}
await browser.close()

// zod 4 probes `new Function('')` once per load (vendor-forms chunk) and
// falls back by itself: the one known, harmless violation.
const real = problems.filter((p) => !/blocked eval in \S*vendor-forms/.test(p))
const evalOnly = problems.filter((p) => !real.includes(p))
if (evalOnly.length) console.log(`  ignored (zod eval probe): ${evalOnly.length}`)
if (real.length) {
  console.log(real.map((p) => `VIOLATION ${p}`).join('\n'))
  process.exit(1)
}
console.log('  no CSP violations')
