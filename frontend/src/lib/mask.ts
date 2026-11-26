/**
 * Account-number masking, done as the number is typed so the full number never
 * reaches Go, the logs or the database. Twelve characters or more keep the first
 * and last 4 (6225****1234); shorter numbers, or ones whose first four contain *,
 * keep only the last 4. A number pasted already masked also works.
 */

const MIN_LENGTH = 4
const LONG_LENGTH = 12

/** Masks a typed account number, or returns "" when it cannot be masked yet. */
export function maskAccountNo(raw: string): string {
  const text = raw.replace(/[\s-]/g, "").replace(/[^0-9A-Za-z*]/g, "")
  if (text.length < MIN_LENGTH || text.startsWith("*")) {
    return ""
  }
  const last4 = text.slice(-4)
  if (!/^[0-9A-Za-z]{4}$/.test(last4)) {
    return ""
  }
  const first4 = text.slice(0, 4)
  if (text.length >= LONG_LENGTH && !first4.includes("*")) {
    return `${first4}****${last4}`
  }
  return `****${last4}`
}

/** Shows a stored masked number with spaces: "6225 **** 1234", or "尾号 1234". */
export function displayAccountNo(masked: string): string {
  if (!masked) {
    return ""
  }
  const [prefix, suffix] = masked.split("****")
  if (!suffix) {
    return masked
  }
  if (prefix) {
    return `${prefix} **** ${suffix}`
  }
  return `尾号 ${suffix}`
}
