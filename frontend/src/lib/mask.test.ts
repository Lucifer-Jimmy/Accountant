import { describe, expect, it } from "vitest"

import { displayAccountNo, maskAccountNo } from "./mask"

describe("maskAccountNo", () => {
  it("keeps the first 4 and last 4 of a long number", () => {
    expect(maskAccountNo("6225 1234 5678 1234")).toBe("6225****1234")
    expect(maskAccountNo("6225123456781234")).toBe("6225****1234")
    expect(maskAccountNo("6225-1234-5678-1234")).toBe("6225****1234")
  })

  it("keeps only the last 4 of a short number", () => {
    expect(maskAccountNo("12345")).toBe("****2345")
    expect(maskAccountNo("1234")).toBe("****1234")
  })

  it("keeps only the last 4 when the first four contain a star", () => {
    expect(maskAccountNo("12*4567890123")).toBe("****0123")
  })

  it("accepts letters, so brokerage accounts work too", () => {
    expect(maskAccountNo("A1234567890123")).toBe("A123****0123")
  })

  it("refuses fewer than four characters", () => {
    expect(maskAccountNo("")).toBe("")
    expect(maskAccountNo("12")).toBe("")
  })

  it("keeps a pasted masked number as it is", () => {
    expect(maskAccountNo("6225****1234")).toBe("6225****1234")
  })

  it("collapses a masked number whose first four contain a star", () => {
    expect(maskAccountNo("12**5678901234")).toBe("****1234")
  })
})

describe("displayAccountNo", () => {
  it("shows the prefix with spaces", () => {
    expect(displayAccountNo("6225****1234")).toBe("6225 **** 1234")
  })

  it("shows 尾号 when there is no prefix", () => {
    expect(displayAccountNo("****1234")).toBe("尾号 1234")
  })

  it("passes through an empty value", () => {
    expect(displayAccountNo("")).toBe("")
  })
})
