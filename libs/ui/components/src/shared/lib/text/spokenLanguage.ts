const FALLBACK = 'en'

const getBase = (tag: string): string => tag.split('-')[0]?.toLowerCase() ?? ''

/**
 * The tag closest to the language of the device: the same tag, then the same language, then
 * English. It is undefined where none matches.
 */
export function findSpokenLanguage(device: string, tags: readonly string[]): string | undefined {
  const base = getBase(device)
  return (
    tags.find((tag) => tag.toLowerCase() === device.toLowerCase()) ??
    tags.find((tag) => tag.toLowerCase() === base) ??
    tags.find((tag) => getBase(tag) === base) ??
    tags.find((tag) => tag === FALLBACK)
  )
}
