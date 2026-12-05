/**
 * The icon a vault gives itself through its name: an emoji the name starts with.
 */

/** What a grapheme must start with to be drawn as a picture: not the text-only characters that are emoji in the standard too, such as digits, `#` and `©`. */
const PICTURE =
  /^(?:\p{Regional_Indicator}{2}|[0-9#*]\uFE0F?\u20E3|\p{Emoji_Presentation}|\p{Extended_Pictographic}\uFE0F)/u

const segmenter = new Intl.Segmenter(undefined, { granularity: 'grapheme' })

/** A vault name taken apart: the emoji it starts with, if any, and the name as it is read beside it. */
export interface VaultName {
  readonly emoji: string
  readonly label: string
}

/**
 * Splits a name into its leading emoji and the rest, without the space after the emoji.
 * A name that is only an emoji keeps it as the label too, so a row is never unnamed.
 */
export const splitVaultName = (name: string): VaultName => {
  const first = segmenter.segment(name)[Symbol.iterator]().next().value?.segment ?? ''
  if (!PICTURE.test(first)) return { emoji: '', label: name }
  const label = name.slice(first.length).trimStart()
  return { emoji: first, label: label === '' ? first : label }
}
