const entities = new Map([
  ['amp', '&'],
  ['AMP', '&'],
  ['quot', '"'],
  ['QUOT', '"'],
  ['apos', "'"],
  ['lt', '<'],
  ['LT', '<'],
  ['gt', '>'],
  ['GT', '>'],
  ['num', '#'],
  ['lowbar', '_'],
  ['nbsp', '\u00a0'],
])

export function decodeEntities(value: string): string {
  return value.replace(/&(#\d+|#x[\da-f]+|[a-z][a-z\d]*);/giu, (entity, name: string) => {
    if (!name.startsWith('#')) return entities.get(name) ?? entity
    const number = Number(name.slice(1).replace(/^x/iu, '0x'))
    return number > 0 && number <= 0x10ffff ? String.fromCodePoint(number) : entity
  })
}

function getCandidates(srcset: string): string[] {
  const paths: string[] = []
  const candidates = /[^\s,][^\s]*/gu
  let match = candidates.exec(srcset)
  while (match) {
    const url = match[0]
    paths.push(url.replace(/,+$/u, ''))
    if (!url.endsWith(',')) {
      const comma = srcset.indexOf(',', candidates.lastIndex)
      if (comma < 0) break
      candidates.lastIndex = comma + 1
    }
    match = candidates.exec(srcset)
  }
  return paths
}

export function getHtmlAddresses(source: string): string[] {
  const paths: string[] = []
  const tags = source.matchAll(/<(?:img|source)\b(?:[^>"']|"[^"]*"|'[^']*')*>/giu)
  for (const tag of tags) {
    const attributes = tag[0].matchAll(
      /([^\s"'=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>]+)))?/gu,
    )
    for (const attribute of attributes) {
      const key = attribute[1]?.toLowerCase()
      if (key !== 'src' && key !== 'srcset') continue
      const raw = attribute.slice(2).find((part) => part !== undefined)
      const value = decodeEntities(raw?.trim() ?? '')
      if (key === 'srcset') paths.push(...getCandidates(value))
      else if (value) paths.push(value)
    }
  }
  return paths
}
