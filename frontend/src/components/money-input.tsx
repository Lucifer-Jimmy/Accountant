import * as React from "react"

import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
  InputGroupText,
} from "@/components/ui/input-group"
import { normalizeAmount, toHalfWidth } from "@/lib/money"
import { cn } from "@/lib/utils"

/**
 * MoneyInput is the one text field for amounts; Go parses what it holds. Typing
 * only maps full-width characters, so a leading "-" or "." stays, and leaving the
 * field drops thousands separators and currency signs.
 */
export function MoneyInput({
  value,
  onValueChange,
  currency,
  placeholder = "0.00",
  className,
  align = "right",
  onBlur,
  ...props
}: {
  value: string
  onValueChange: (value: string) => void
  currency?: string
  align?: "left" | "right"
} & Omit<React.ComponentProps<"input">, "value" | "onChange">) {
  const foreign = currency !== undefined && currency !== "CNY"
  return (
    <InputGroup className={cn(className)}>
      <InputGroupInput
        inputMode="decimal"
        autoComplete="off"
        spellCheck={false}
        value={value}
        placeholder={placeholder}
        onChange={(event) => onValueChange(toHalfWidth(event.target.value))}
        onBlur={(event) => {
          onValueChange(normalizeAmount(event.target.value))
          onBlur?.(event)
        }}
        className={cn("num text-sm", align === "right" ? "text-right" : "text-left")}
        {...props}
      />
      {foreign ? (
        <InputGroupAddon align="inline-end">
          <InputGroupText className="text-xs">{currency}</InputGroupText>
        </InputGroupAddon>
      ) : null}
    </InputGroup>
  )
}
