export interface Header {
  readonly name: string
  readonly marker: string
  readonly isFoldable: boolean
  readonly isClosed: boolean
  readonly icon: string
}

const icons = new Map([
  ['info', 'ⓘ'],
  ['tip', '◇'],
  ['warning', '⚠'],
  ['danger', '⛔︎'],
  ['quote', '❝'],
  ['todo', '□'],
])

export function readHeader(text: string): Header | undefined {
  const match = /^\[!([\w-]+)\]([+-]?)(?:\s+|$)/u.exec(text)
  if (!match?.[1]) return undefined
  const name = match[1]
  return {
    name,
    marker: match[0],
    isFoldable: Boolean(match[2]),
    isClosed: match[2] === '-',
    icon: icons.get(name.toLowerCase()) ?? '✎',
  }
}
