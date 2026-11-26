/**
 * Desktop behaviour for the WebView2 window, covering what Wails leaves on: a
 * modified or middle click on a link (it opens a bare browser window),
 * middle-button autoscroll, links dragged in from other programs, touchpad pinch
 * zoom (a wheel event with Ctrl) and Ctrl+A outside a text field. The right-click
 * menu and the no-select CSS live in components/edit-context-menu.tsx and index.css.
 */

const TEXT_INPUT_TYPES = new Set(["text", "search", "url", "tel", "email", "password", "number"])

/** The text field an event happened in, or null. */
export function textFieldOf(
  target: EventTarget | null,
): HTMLInputElement | HTMLTextAreaElement | null {
  if (target instanceof HTMLTextAreaElement) {
    return target
  }
  if (target instanceof HTMLInputElement && TEXT_INPUT_TYPES.has(target.type)) {
    return target
  }
  return null
}

/** Whether the target accepts typed text: a text field or editable content. */
export function isEditable(target: EventTarget | null): boolean {
  if (textFieldOf(target)) {
    return true
  }
  return target instanceof HTMLElement && target.isContentEditable
}

/** Installs the guards once, before the app renders. */
export function installDesktopGuards() {
  document.addEventListener(
    "click",
    (event) => {
      if ((event.ctrlKey || event.shiftKey || event.metaKey) && linkOf(event.target)) {
        event.preventDefault()
      }
    },
    true,
  )
  document.addEventListener(
    "auxclick",
    (event) => {
      if (event.button === 1 && linkOf(event.target)) {
        event.preventDefault()
      }
    },
    true,
  )
  document.addEventListener(
    "mousedown",
    (event) => {
      if (event.button === 1) {
        event.preventDefault()
      }
    },
    true,
  )

  // Text may still be dragged into a text field, as in any desktop program.
  document.addEventListener("dragover", (event) => {
    if (isEditable(event.target)) {
      return
    }
    event.preventDefault()
    if (event.dataTransfer) {
      event.dataTransfer.dropEffect = "none"
    }
  })
  document.addEventListener("drop", (event) => {
    if (!isEditable(event.target)) {
      event.preventDefault()
    }
  })

  document.addEventListener(
    "wheel",
    (event) => {
      if (event.ctrlKey) {
        event.preventDefault()
      }
    },
    { passive: false },
  )

  document.addEventListener("keydown", (event) => {
    if (
      (event.ctrlKey || event.metaKey) &&
      event.key.toLowerCase() === "a" &&
      !isEditable(event.target)
    ) {
      event.preventDefault()
    }
  })
}

function linkOf(target: EventTarget | null): HTMLAnchorElement | null {
  return target instanceof Element ? target.closest("a[href]") : null
}
