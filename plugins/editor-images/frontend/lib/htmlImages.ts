import { doc } from '@numen/ui'

export function decodeEntities(value: string): string {
  if (!value.includes('&')) return value
  const decoder = doc.createElement('textarea')
  return value.replace(/&(?:#\d+|#x[\da-f]+|[a-z][a-z\d]*);/giu, (entity) => {
    decoder.innerHTML = entity
    return decoder.value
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
      const value = decodeEntities((attribute[2] ?? attribute[3] ?? attribute[4] ?? '').trim())
      if (key === 'srcset') paths.push(...getCandidates(value))
      else if (value) paths.push(value)
    }
  }
  return paths
}
