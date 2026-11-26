import { useEffect } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { Events } from "@wailsio/runtime"

/**
 * useLedgerChanged reloads open views when Go emits ledger:changed. It
 * invalidates every query, since a correction to one month changes the months
 * after it.
 */
export function useLedgerChanged() {
  const queryClient = useQueryClient()
  useEffect(() => {
    const unsubscribe = Events.On("ledger:changed", () => {
      void queryClient.invalidateQueries()
    })
    return () => {
      unsubscribe()
    }
  }, [queryClient])
}
