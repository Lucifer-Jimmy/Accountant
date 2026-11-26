import { useEffect } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"

import { SettingsService } from "@bindings/accountant/internal/store"
import { mergeSettings } from "@/lib/settings"

export type Theme = "light" | "dark" | "system"

/**
 * useThemeSetting applies the theme stored in Go's settings to <html> as the
 * `dark` class; a `system` theme follows Windows while the window is open.
 */
export function useThemeSetting(defaultTheme: Theme = "system"): Theme {
  const { data } = useQuery({
    queryKey: ["settings"],
    queryFn: () => SettingsService.Get(),
  })
  const theme = (data?.theme as Theme | undefined) ?? defaultTheme

  useEffect(() => {
    const root = document.documentElement
    const dark = window.matchMedia("(prefers-color-scheme: dark)")
    const apply = () => {
      const isDark = theme === "dark" || (theme === "system" && dark.matches)
      root.classList.toggle("dark", isDark)
      root.style.colorScheme = isDark ? "dark" : "light"
    }
    apply()
    if (theme !== "system") {
      return
    }
    dark.addEventListener("change", apply)
    return () => {
      dark.removeEventListener("change", apply)
    }
  }, [theme])

  return theme
}

/** useSetTheme stores a new theme in Go's settings. */
export function useSetTheme() {
  const queryClient = useQueryClient()
  const settings = useQuery({ queryKey: ["settings"], queryFn: () => SettingsService.Get() })
  return useMutation({
    mutationFn: (theme: Theme) => {
      const input = mergeSettings(settings.data, { theme })
      if (!input) {
        throw new Error("设置还没读出来")
      }
      return SettingsService.Set(input)
    },
    onSuccess: (saved) => queryClient.setQueryData(["settings"], saved),
  })
}
