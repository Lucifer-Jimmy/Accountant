import * as React from "react"
import { CalendarDays, ChevronLeft, ChevronRight } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { formatPeriod } from "@/lib/money"
import { cn } from "@/lib/utils"

/**
 * MonthPicker is a themed stand-in for <input type="month">, which Windows draws
 * as an unstyled native control. Its value is a "YYYY-MM" period, empty when
 * nothing is chosen.
 */
export function MonthPicker({
  value,
  onChange,
  placeholder = "选择月份",
  disabled,
  className,
  id,
}: {
  value: string
  onChange: (period: string) => void
  placeholder?: string
  disabled?: boolean
  className?: string
  /** Lets a FieldLabel point at the trigger. */
  id?: string
}) {
  const [open, setOpen] = React.useState(false)
  // The year shown in the panel. null means "follow the value", which keeps
  // the panel on the right year each time it opens without an effect.
  const [pickedYear, setPickedYear] = React.useState<number | null>(null)
  const selectedYear = value ? Number(value.slice(0, 4)) : Number(currentPeriod().slice(0, 4))
  const year = pickedYear ?? selectedYear

  const choose = (month: number) => {
    onChange(`${year}-${String(month).padStart(2, "0")}`)
    setOpen(false)
  }

  const selectedMonth = value ? Number(value.slice(5, 7)) : 0

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        if (next) {
          setPickedYear(null) // start on the value's year
        }
        setOpen(next)
      }}
    >
      <PopoverTrigger asChild>
        <Button
          type="button"
          id={id}
          variant="outline"
          disabled={disabled}
          className={cn("justify-start font-normal", !value && "text-muted-foreground", className)}
        >
          <CalendarDays className="text-muted-foreground" />
          <span className="truncate">{value ? formatPeriod(value) : placeholder}</span>
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-64" align="start">
        <div className="mb-3 flex items-center justify-between">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="上一年"
            onClick={() => setPickedYear(year - 1)}
          >
            <ChevronLeft />
          </Button>
          <span className="text-sm font-medium">{year}年</span>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="下一年"
            onClick={() => setPickedYear(year + 1)}
          >
            <ChevronRight />
          </Button>
        </div>
        <div className="grid grid-cols-3 gap-1">
          {Array.from({ length: 12 }, (_, index) => {
            const month = index + 1
            const active = selectedYear === year && selectedMonth === month
            return (
              <Button
                key={month}
                type="button"
                variant={active ? "default" : "ghost"}
                size="sm"
                onClick={() => choose(month)}
              >
                {month}月
              </Button>
            )
          })}
        </div>
        <div className="mt-3 flex justify-between border-t pt-2">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              // Year and month both come from the clock: the panel's year would
              // make "本月" mean 2025-11 after browsing 2025.
              onChange(currentPeriod())
              setOpen(false)
            }}
          >
            本月
          </Button>
          <Button variant="ghost" size="sm" onClick={() => setOpen(false)}>
            取消
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  )
}

function currentPeriod(): string {
  const now = new Date()
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`
}
