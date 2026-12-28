/** Splits a text into its words, each with the blank before it; a blank at the end is a part of its own. */
export function splitWords(text: string): readonly string[] {
  return text.match(/\s*\S+|\s+$/gu) ?? []
}

/** Whether two words differ at most in case, punctuation or the blank before them. */
export function isSameWord(one: string, other: string): boolean {
  return getLetters(one) === getLetters(other)
}

/** Whether `next` is the word `previous` with more letters at its end. */
export function isLongerWord(previous: string, next: string): boolean {
  return getLetters(next).startsWith(getLetters(previous))
}

/**
 * Finds for each word of the next text the index of the previous word whose place it takes: the word that stays, or
 * the one it replaces. A word that takes no place has none.
 */
export function pairWords(
  previous: readonly string[],
  next: readonly string[],
): readonly (number | undefined)[] {
  const pairs: (number | undefined)[] = next.map(() => undefined)
  let from = 0
  let to = 0
  for (const [stayed, place] of findCommonWords(previous.map(getLetters), next.map(getLetters))) {
    while (from < stayed && to < place) pairs[to++] = from++
    pairs[place] = stayed
    from = stayed + 1
    to = place + 1
  }
  while (from < previous.length && to < next.length) pairs[to++] = from++
  return pairs
}

function getLetters(word: string): string {
  return word.toLowerCase().replace(/[^\p{L}\p{M}\p{N}]/gu, '')
}

type WordPair = readonly [previous: number, next: number]

function findCommonWords(previous: readonly string[], next: readonly string[]): WordPair[] {
  const shorter = Math.min(previous.length, next.length)
  let start = 0
  while (start < shorter && previous[start] === next[start]) start++
  let end = 0
  while (end < shorter - start && previous.at(-1 - end) === next.at(-1 - end)) end++
  return [
    ...Array.from({ length: start }, (_, index): WordPair => [index, index]),
    ...findLongestCommonWords(
      previous.slice(start, previous.length - end),
      next.slice(start, next.length - end),
    ).map(([one, other]): WordPair => [start + one, start + other]),
    ...Array.from({ length: end }, (_, index): WordPair => [
      previous.length - end + index,
      next.length - end + index,
    ]),
  ]
}

/** The pairs of the longest common subsequence. */
function findLongestCommonWords(previous: readonly string[], next: readonly string[]): WordPair[] {
  const lengths: number[][] = []
  const getLength = (one: number, other: number) => lengths[one]?.[other] ?? 0
  for (let one = previous.length - 1; one >= 0; one--) {
    const row: number[] = []
    lengths[one] = row
    for (let other = next.length - 1; other >= 0; other--) {
      row[other] =
        previous[one] === next[other]
          ? getLength(one + 1, other + 1) + 1
          : Math.max(getLength(one + 1, other), row[other + 1] ?? 0)
    }
  }
  const pairs: WordPair[] = []
  let one = 0
  let other = 0
  while (getLength(one, other) > 0) {
    if (previous[one] === next[other]) pairs.push([one++, other++])
    else if (getLength(one + 1, other) >= getLength(one, other + 1)) one++
    else other++
  }
  return pairs
}
