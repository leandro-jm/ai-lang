import assert from "node:assert/strict"
import { spawn } from "node:child_process"
import { once } from "node:events"
import { mkdtemp, rm } from "node:fs/promises"
import { createServer } from "node:net"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { after, before, test } from "node:test"
import { chromium, expect } from "playwright/test"

const host = "127.0.0.1"
const root = new URL("../../", import.meta.url)
let browser

before(async () => {
  browser = await chromium.launch({
    executablePath: process.env.CHROMIUM_PATH,
    args: ["--disable-gpu"]
  })
})
after(() => browser?.close())

async function startServer(t, target) {
  const probe = createServer().listen(0, host)
  await once(probe, "listening")
  const { port } = probe.address()
  await new Promise(resolve => probe.close(resolve))

  const temp = await mkdtemp(join(tmpdir(), "oncall-browser-"))
  const [command, ...args] = target === "native" ? ["./bin/ailang"] :
    [process.env.PYTHON || "python3", "-m", "http.server", String(port), "--bind", host, "--directory", "demo/dist"]
  const server = spawn(command, args, {
    cwd: root,
    env: {
      ...process.env, PORT: String(port), DB_PATH: join(temp, "oncall.db"),
      ADMIN_PASSWORD: "oncall-admin", VIEWER_PASSWORD: "oncall-viewer"
    }
  })
  let log = ""
  server.stderr.on("data", chunk => { log += chunk })
  t.after(async () => {
    if (server.kill()) await once(server, "exit")
    await rm(temp, { recursive: true, force: true })
  })
  await once(server, "spawn")
  const url = `http://${host}:${port}`
  await expect.poll(async () => {
    if (server.exitCode !== null) throw new Error(log)
    return fetch(url, { signal: AbortSignal.timeout(1000) }).then(r => r.ok, () => false)
  }, { timeout: 10000 }).toBe(true)
  return url
}

for (const target of ["native", "wasm"]) {
  for (const width of [1200, 390]) {
    test(`${target} at ${width}px`, async t => {
      const url = await startServer(t, target)
      const page = await browser.newPage({
        viewport: { width, height: 860 }, isMobile: width === 390, hasTouch: width === 390, locale: "en-US"
      })
      t.after(() => page.close())
      page.setDefaultTimeout(10000)
      const errors = []
      page.on("pageerror", error => errors.push(error.message))
      await page.goto(url)
      await expect(page.locator(".credentials h2")).toHaveText(target === "wasm" ? "Try OnCall" : "Sign in to OnCall")
      await page.locator("#demo-admin").click()
      await expect(page.locator("#role")).toHaveText("Administrator")
      await expect(page.locator("#tickets")).toContainText("Leaking pipe")
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "Horizontal overflow")

      await page.locator("#new-ticket").click()
      await page.locator("#field-title").fill("Repair gate")
      await page.locator("#field-site").fill("Front desk")
      await page.locator("#field-priority").selectOption({ label: "High" })
      await page.locator("#save").click()
      const ticket = page.locator("#tickets").getByText("Repair gate", { exact: true })
      await ticket.click()
      await page.locator("#edit").click()
      await page.locator("#field-status").selectOption({ label: "Done" })
      await page.locator("#save").click()
      await expect(page.locator("#modal")).toBeHidden()
      await page.locator("#logout").click()
      await expect(page.locator("#access")).toBeVisible()

      // A reload also starts a fresh WASM instance, exercising browser storage.
      await page.reload()
      await page.locator("#demo-viewer").click()
      await expect(page.locator("#role")).toHaveText("Viewer")
      await expect(page.locator("#new-ticket")).toBeHidden()
      await page.locator("#search").fill("Repair gate")
      await ticket.click()
      await expect(page.locator("#modal .pill")).toHaveText("Done")
      await expect(page.locator("#modal .history-entry")).toHaveCount(2)
      await expect(page.locator("#edit, #archive")).toHaveCount(0)
      assert.deepEqual(errors, [])
    })
  }
}
