import { Fragment, useEffect, useLayoutEffect, useRef, useState } from "react"
import { createPortal } from "react-dom"
import { Clipboard } from "@wailsio/runtime"
import { toast } from "sonner"

import { textFieldOf } from "@/lib/desktop"
import { cn } from "@/lib/utils"

type Action = "cut" | "copy" | "paste" | "selectAll"

type Entry = {
  action: Action
  label: string
  shortcut: string
  enabled: boolean
  separatorBefore?: boolean
}

type Menu = { x: number; y: number; target: HTMLElement; entries: Entry[] }

/**
 * EditContextMenu replaces the WebView2 right-click menu, which gives the window
 * away as a web page. It shows only in a text field or over selected text and
 * never takes focus, so each command acts on exactly what was right-clicked;
 * pasting goes through Wails to avoid WebView2's clipboard prompt.
 */
export function EditContextMenu() {
  const [menu, setMenu] = useState<Menu | null>(null)
  const [active, setActive] = useState(-1)
  const panel = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const onContextMenu = (event: MouseEvent) => {
      // Development builds keep the browser menu on Shift+right-click, for
      // its "Inspect" entry.
      if (import.meta.env.DEV && event.shiftKey) {
        return
      }
      event.preventDefault()
      const target = event.target instanceof HTMLElement ? event.target : null
      const entries = target ? entriesFor(target) : []
      if (!target || entries.length === 0) {
        setMenu(null)
        return
      }
      // A menu opened from the keyboard (the menu key, Shift+F10) has no
      // pointer position: it opens under the field instead.
      let x = event.clientX
      let y = event.clientY
      if (x === 0 && y === 0) {
        const rect = target.getBoundingClientRect()
        x = rect.left
        y = rect.bottom
      }
      setActive(-1)
      setMenu({ x, y, target, entries })
    }
    document.addEventListener("contextmenu", onContextMenu)
    return () => document.removeEventListener("contextmenu", onContextMenu)
  }, [])

  // While open, the menu owns the keyboard and closes on whatever would close a
  // native one. Listeners capture on window so Escape reaches the menu before an
  // open dialog, which would otherwise close too.
  useEffect(() => {
    if (!menu) {
      return
    }
    const close = () => setMenu(null)
    const onPointerDown = (event: PointerEvent) => {
      if (!panel.current?.contains(event.target as Node)) {
        close()
      }
    }
    const onKeyDown = (event: KeyboardEvent) => {
      const stop = () => {
        event.preventDefault()
        event.stopImmediatePropagation()
      }
      const enabled = menu.entries.flatMap((entry, index) => (entry.enabled ? [index] : []))
      switch (event.key) {
        case "Escape":
          stop()
          close()
          return
        case "ArrowDown":
        case "ArrowUp": {
          stop()
          if (enabled.length === 0) {
            return
          }
          const at = enabled.indexOf(active)
          const next =
            event.key === "ArrowDown"
              ? (at + 1) % enabled.length
              : at <= 0
                ? enabled.length - 1
                : at - 1
          setActive(enabled[next])
          return
        }
        case "Enter": {
          stop()
          const entry = menu.entries[active]
          if (entry?.enabled) {
            run(entry.action, menu.target)
          }
          close()
          return
        }
        default:
          // Any other key dismisses the menu and does its usual job, so
          // Ctrl+V still pastes.
          close()
      }
    }
    window.addEventListener("pointerdown", onPointerDown, true)
    window.addEventListener("keydown", onKeyDown, true)
    window.addEventListener("scroll", close, true)
    window.addEventListener("resize", close)
    window.addEventListener("blur", close)
    return () => {
      window.removeEventListener("pointerdown", onPointerDown, true)
      window.removeEventListener("keydown", onKeyDown, true)
      window.removeEventListener("scroll", close, true)
      window.removeEventListener("resize", close)
      window.removeEventListener("blur", close)
    }
  }, [menu, active])

  // Keep the menu inside the window: it opens to the left of or above the
  // pointer when there is no room to the right or below.
  useLayoutEffect(() => {
    const element = panel.current
    if (!menu || !element) {
      return
    }
    const margin = 4
    const flipX = menu.x + element.offsetWidth + margin > window.innerWidth
    const flipY = menu.y + element.offsetHeight + margin > window.innerHeight
    element.style.left = `${flipX ? Math.max(margin, menu.x - element.offsetWidth) : menu.x}px`
    element.style.top = `${flipY ? Math.max(margin, menu.y - element.offsetHeight) : menu.y}px`
    element.style.transformOrigin = `${flipY ? "bottom" : "top"} ${flipX ? "right" : "left"}`
  }, [menu])

  if (!menu) {
    return null
  }

  return createPortal(
    <div
      ref={panel}
      role="menu"
      aria-label="编辑"
      className="bg-popover text-popover-foreground animate-in fade-in-0 zoom-in-95 pointer-events-auto fixed z-[100] min-w-44 rounded-md border p-1 shadow-lg duration-100 select-none"
      style={{ left: menu.x, top: menu.y }}
      // A press inside the menu must not move focus or the selection, and an
      // open dialog must not read it as a click outside itself.
      onPointerDown={(event) => event.stopPropagation()}
      onMouseDown={(event) => {
        event.preventDefault()
        event.stopPropagation()
      }}
    >
      {menu.entries.map((entry, index) => (
        <Fragment key={entry.action}>
          {entry.separatorBefore ? (
            <div role="separator" className="bg-border -mx-1 my-1 h-px" />
          ) : null}
          <div
            role="menuitem"
            aria-disabled={!entry.enabled}
            className={cn(
              "flex cursor-default items-center gap-8 rounded-sm px-2 py-1.5 text-sm",
              !entry.enabled && "opacity-40",
              entry.enabled && index === active && "bg-accent text-accent-foreground",
            )}
            onMouseEnter={() => setActive(entry.enabled ? index : -1)}
            onMouseLeave={() => setActive(-1)}
            onClick={() => {
              if (!entry.enabled) {
                return
              }
              run(entry.action, menu.target)
              setMenu(null)
            }}
          >
            <span>{entry.label}</span>
            <span className="text-muted-foreground ml-auto text-xs">{entry.shortcut}</span>
          </div>
        </Fragment>
      ))}
    </div>,
    document.body,
  )
}

/** The commands that make sense where the user right-clicked. */
function entriesFor(target: HTMLElement): Entry[] {
  const field = textFieldOf(target)
  if (field) {
    const editable = !field.readOnly && !field.disabled
    const secret = field.type === "password"
    const selected = hasSelection(field)
    return [
      {
        action: "cut",
        label: "剪切",
        shortcut: "Ctrl+X",
        enabled: editable && selected && !secret,
      },
      { action: "copy", label: "复制", shortcut: "Ctrl+C", enabled: selected && !secret },
      { action: "paste", label: "粘贴", shortcut: "Ctrl+V", enabled: editable },
      {
        action: "selectAll",
        label: "全选",
        shortcut: "Ctrl+A",
        enabled: field.value !== "",
        separatorBefore: true,
      },
    ]
  }
  if ((window.getSelection()?.toString() ?? "").trim() === "") {
    return []
  }
  return [{ action: "copy", label: "复制", shortcut: "Ctrl+C", enabled: true }]
}

/**
 * hasSelection says whether the field has text selected. A number field reports
 * no selection range, so its whole value counts.
 */
function hasSelection(field: HTMLInputElement | HTMLTextAreaElement): boolean {
  if (field.selectionStart === null) {
    return field.value !== ""
  }
  return field.selectionStart !== field.selectionEnd
}

function selectedText(field: HTMLInputElement | HTMLTextAreaElement | null): string {
  if (!field) {
    return window.getSelection()?.toString() ?? ""
  }
  if (field.selectionStart === null || field.selectionEnd === null) {
    return field.value
  }
  return field.value.slice(field.selectionStart, field.selectionEnd)
}

function run(action: Action, target: HTMLElement) {
  const field = textFieldOf(target)
  if (field && field.selectionStart === null && (action === "copy" || action === "cut")) {
    field.select()
  }
  switch (action) {
    case "copy": {
      // execCommand copies with the click as permission, rich text included;
      // the Wails clipboard is the fallback.
      if (!document.execCommand("copy")) {
        void Clipboard.SetText(selectedText(field)).catch(() => toast.error("无法写入剪贴板"))
      }
      return
    }
    case "cut": {
      if (document.execCommand("cut")) {
        return
      }
      // The text leaves the field only once it is safely on the clipboard.
      void Clipboard.SetText(selectedText(field))
        .then(() => {
          target.focus()
          document.execCommand("delete")
        })
        .catch(() => toast.error("无法写入剪贴板"))
      return
    }
    case "paste":
      // insertText edits the field the way typing does: it lands in the
      // undo history and fires the input event React listens to.
      void Clipboard.Text()
        .then((text) => {
          target.focus()
          document.execCommand("insertText", false, text)
        })
        .catch(() => toast.error("无法读取剪贴板"))
      return
    case "selectAll":
      field?.select()
      return
  }
}
