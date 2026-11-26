// Captures the running desktop window through WebView2's DevTools protocol.
//
//   node tools/capture.mjs <out.png> [hash-route]
//
// Requires ACCOUNTANT_DEBUG_PORT=9333 on the app. It is a development aid: it
// opens a WebSocket to the page target, navigates by hash, and asks the renderer
// for a screenshot. Setting CAPTURE_EXPR evaluates a script and prints its JSON
// result instead of screenshotting.
import { writeFile } from "node:fs/promises"

const out = process.argv[2] ?? "window.png"
const rawRoute = process.argv[3] ?? null
// Git Bash rewrites a bare "#/..." argument into a path, so accept it with or
// without the leading slash and always re-add one.
const route = rawRoute === null ? null : `#/${rawRoute.replace(/^#?\/*/, "")}`
const PORT = process.env.ACCOUNTANT_DEBUG_PORT ?? "9333"
const expr = process.env.CAPTURE_EXPR ?? null

const list = await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json()
const page = list.find((entry) => entry.type === "page")
if (!page) {
  console.error("no page target")
  process.exit(1)
}

const socket = new WebSocket(page.webSocketDebuggerUrl)
let nextId = 0
const pending = new Map()

function send(method, params = {}) {
  const id = ++nextId
  socket.send(JSON.stringify({ id, method, params }))
  return new Promise((resolve, reject) => pending.set(id, { resolve, reject }))
}

socket.addEventListener("message", (event) => {
  const message = JSON.parse(event.data)
  if (message.id && pending.has(message.id)) {
    const { resolve, reject } = pending.get(message.id)
    pending.delete(message.id)
    if (message.error) {
      reject(new Error(JSON.stringify(message.error)))
    } else {
      resolve(message.result)
    }
  }
})

await new Promise((resolve, reject) => {
  socket.addEventListener("open", resolve, { once: true })
  socket.addEventListener("error", reject, { once: true })
})

if (route) {
  await send("Runtime.evaluate", {
    expression: `history.replaceState(null, "", ${JSON.stringify(route)});
      window.dispatchEvent(new HashChangeEvent("hashchange"))`,
  })
  await new Promise((resolve) => setTimeout(resolve, 900))
}

if (expr) {
  const result = await send("Runtime.evaluate", {
    expression: expr,
    returnByValue: true,
    awaitPromise: true,
  })
  console.log(JSON.stringify(result.result?.value ?? result.result, null, 1))
  socket.close()
  process.exit(0)
}

const state = await send("Runtime.evaluate", {
  expression: `JSON.stringify({
    href: location.href,
    title: document.querySelector("h1")?.textContent ?? null,
    error: document.querySelector('[role="alert"]')?.innerText ?? null,
    rows: document.querySelectorAll("tbody tr").length,
    charts: document.querySelectorAll('[data-slot="chart"]').length,
  })`,
  returnByValue: true,
})

const shot = await send("Page.captureScreenshot", { format: "png", captureBeyondViewport: false })
await writeFile(out, Buffer.from(shot.data, "base64"))
console.log(state.result.value)
console.log("saved", out)
socket.close()
