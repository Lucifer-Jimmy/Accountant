import * as React from "react"
import { CalendarDays, ChevronLeft, ChevronRight } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import {
  currentWeek,
  formatWeek,
  weekNumber,
  weekRangeLabel,
  weekRangeShort,
  weekYear,
  weeksInYear,
} from "@/lib/week"
import { cn } from "@/lib/utils"

/**
 * WeekPicker replaces a native week input, which Windows draws unstyled. It lists
 * a year of ISO weeks with their dates, so a week is picked by reading its Monday
 * rather than counting; the value is a week key, "2026-W46".
 */
export function WeekPicker({
  value,
  onChange,
  disabled,
  className,
}: {
  value: string
  onChange: (week: string) => void
  disabled?: boolean
  className?: string
}) {
  const [open, setOpen] = React.useState(false)
  // The year shown in the panel. null means "follow the value", which keeps the
  // panel on the right year each time it opens without an effect.
  const [pickedYear, setPickedYear] = React.useState<number | null>(null)
  const selectedYear = value ? weekYear(value) : weekYear(currentWeek())
  const year = pickedYear ?? selectedYear
  const selectedWeek = value ? weekNumber(value) : 0
  const lastWeek = weeksInYear(year)

  const choose = (number: number) => {
    onChange(`${year}-W${String(number).padStart(2, "0")}`)
    setOpen(false)
  }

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
          variant="outline"
          disabled={disabled}
          className={cn("justify-start font-normal", !value && "text-muted-foreground", className)}
        >
          <CalendarDays className="text-muted-foreground" />
          {/* Short forms, since the full week name and date range do not fit the trigger. */}
          <span className="shrink-0">{value ? formatWeek(value) : "选择周"}</span>
          {value ? (
            <span className="text-muted-foreground ml-auto truncate text-xs tabular-nums">
              {weekRangeShort(value)}
            </span>
          ) : null}
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-72" align="start">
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
        <div className="grid max-h-64 grid-cols-4 gap-1 overflow-y-auto pr-1">
          {Array.from({ length: lastWeek }, (_, index) => {
            const number = index + 1
            const week = `${year}-W${String(number).padStart(2, "0")}`
            const active = selectedYear === year && selectedWeek === number
            return (
              <Button
                key={week}
                type="button"
                variant={active ? "default" : "ghost"}
                size="sm"
                title={weekRangeLabel(week)}
                onClick={() => choose(number)}
              >
                {number}
              </Button>
            )
          })}
        </div>
        <div className="mt-3 flex justify-between border-t pt-2">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              // Year and week both come from the clock: the panel's year would make
              // "本周" wrong after browsing another year.
              onChange(currentWeek())
              setOpen(false)
            }}
          >
            本周
          </Button>
          <Button variant="ghost" size="sm" onClick={() => setOpen(false)}>
            取消
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  )
}
