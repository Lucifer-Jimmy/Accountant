import * as React from "react"

const MOBILE_BREAKPOINT = 768

/**
 * useIsMobile answers whether the window is phone-width. It is shadcn/ui's hook
 * with the first read moved out of the effect, so the first render is already
 * right and no state is set during mount.
 */
export function useIsMobile() {
  const query = `(max-width: ${MOBILE_BREAKPOINT - 1}px)`
  const subscribe = React.useCallback(
    (onChange: () => void) => {
      const mql = window.matchMedia(query)
      mql.addEventListener("change", onChange)
      return () => mql.removeEventListener("change", onChange)
    },
    [query],
  )
  return React.useSyncExternalStore(
    subscribe,
    () => window.innerWidth < MOBILE_BREAKPOINT,
    () => false,
  )
}
