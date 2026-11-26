import { describe, expect, it } from "vitest"

import { mergeSettings } from "./settings"

const stored = { autoBackupKeep: 5, theme: "dark", excludeFixedAssets: true }

describe("mergeSettings", () => {
  it("changes only the named fields and keeps the stored ones", () => {
    expect(mergeSettings(stored, { excludeFixedAssets: false })).toEqual({
      autoBackupKeep: 5,
      theme: "dark",
      excludeFixedAssets: false,
    })
  })

  it("returns null until the stored settings have loaded", () => {
    // Saving with defaults here would overwrite the backup count and the theme.
    expect(mergeSettings(undefined, { excludeFixedAssets: true })).toBeNull()
  })
})
