/**
 * errorMessage is the text to show for a failed Go call. Go's errors are already
 * user-facing Simplified Chinese, so it only unwraps what Wails adds.
 */

export function errorMessage(error: unknown): string {
  if (error instanceof Error) {
    return strip(error.message)
  }
  if (typeof error === "string") {
    return strip(error)
  }
  if (error && typeof error === "object" && "message" in error) {
    return strip(String((error as { message: unknown }).message))
  }
  return "发生了未知错误，请重试"
}

function strip(message: string): string {
  // e.g. "Service.SaveMonth: <message>" and the JSON form {"message":"…"}.
  const json = /^\{"message":"(.*)"\}$/s.exec(message)
  if (json) {
    return unescape(json[1])
  }
  const colon = message.indexOf(": ")
  if (colon > 0 && /^[A-Za-z.]+$/.test(message.slice(0, colon))) {
    return message.slice(colon + 2)
  }
  return message
}

function unescape(text: string): string {
  return text.replace(/\\n/g, "\n").replace(/\\"/g, '"')
}
