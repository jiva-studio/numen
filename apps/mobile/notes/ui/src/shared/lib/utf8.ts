/** Returns the length of the text in UTF-8. */
export const getByteLength = (text: string): number => new TextEncoder().encode(text).length

/** Returns the start of the text that takes at most `maxBytes` in UTF-8, with no character cut in two. */
export function cutText(text: string, maxBytes: number): string {
  const bytes = new TextEncoder().encode(text)
  if (bytes.length <= maxBytes) return text
  let end = maxBytes
  while (end > 0 && ((bytes[end] ?? 0) & 0xc0) === 0x80) end--
  return new TextDecoder().decode(bytes.subarray(0, end))
}
