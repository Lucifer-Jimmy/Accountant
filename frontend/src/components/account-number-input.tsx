import * as React from "react"

import { Input } from "@/components/ui/input"
import { displayAccountNo, maskAccountNo } from "@/lib/mask"
import { cn } from "@/lib/utils"

/**
 * AccountNumberInput is the only place a card or account number is typed. The
 * parent only ever receives the masked value, so the full number never reaches
 * Go, the logs or the database.
 */
export function AccountNumberInput({
  value,
  onValueChange,
  className,
  ...props
}: {
  value: string
  onValueChange: (masked: string) => void
} & Omit<React.ComponentProps<"input">, "value" | "onChange">) {
  const [editing, setEditing] = React.useState(false)
  // What the user typed in this session, kept raw so the caret never jumps.
  const [typed, setTyped] = React.useState("")

  const shown = editing ? typed : displayAccountNo(value)
  const masked = maskAccountNo(typed)
  const hint = hintText(masked, value)

  return (
    <div className={cn("grid gap-1", className)}>
      <Input
        {...props}
        type="text"
        inputMode="numeric"
        autoComplete="off"
        spellCheck={false}
        value={shown}
        placeholder="输入卡号或账号，至少 4 位"
        onFocus={() => {
          // Start editing from the digits already saved, so correcting a typo
          // does not begin from an empty box.
          setTyped(value.replace(/\s/g, ""))
          setEditing(true)
        }}
        onChange={(event) => {
          const raw = event.target.value
          setTyped(raw)
          onValueChange(maskAccountNo(raw))
        }}
        onBlur={() => {
          setEditing(false)
          setTyped("")
        }}
      />
      {hint ? (
        <p className="text-muted-foreground text-xs" aria-live="polite">
          {hint}
        </p>
      ) : null}
    </div>
  )
}

// hintText explains what happens to what was typed, in the user's words.
function hintText(masked: string, saved: string): string {
  if (masked) {
    return `保存时会写成 ${displayAccountNo(masked)}，不保存完整号码`
  }
  if (saved) {
    return `已保存为 ${displayAccountNo(saved)}`
  }
  return ""
}
