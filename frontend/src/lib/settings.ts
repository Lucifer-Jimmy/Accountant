import type { Settings } from "@bindings/accountant/internal/store"

/**
 * mergeSettings returns the full settings object to save after changing some
 * fields, or null until the stored ones have loaded: saving earlier would
 * write defaults over the fields this screen does not know.
 */
export function mergeSettings(
  current: Settings | undefined,
  changes: Partial<Settings>,
): Settings | null {
  if (!current) {
    return null
  }
  return { ...current, ...changes }
}
