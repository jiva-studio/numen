const videoHosts = new Set([
  'youtube.com',
  'm.youtube.com',
  'music.youtube.com',
  'youtube-nocookie.com',
  'youtu.be',
])

const videoId = /^[a-zA-Z0-9_-]{11}$/u
const playerOrigin = 'https://www.youtube-nocookie.com'

export interface WebEmbed {
  readonly address: string
  readonly frame: string
  readonly isVideo: boolean
}

function getAddress(value: string): URL | undefined {
  if (!/^https:\/\/[^\s\\]+$/iu.test(value) || !URL.canParse(value)) return
  const address = new URL(value)
  if (address.username || address.password) return
  return address
}

function getVideoId(address: URL, host: string): string {
  const [, kind, id] = address.pathname.split('/')
  if (host === 'youtu.be') return kind ?? ''
  if (address.pathname === '/watch') return address.searchParams.get('v') ?? ''
  return kind && ['embed', 'shorts', 'live', 'v'].includes(kind) ? (id ?? '') : ''
}

export function readVideo(value: string): WebEmbed | undefined {
  const address = getAddress(value)
  if (!address || address.port) return
  const host = address.hostname.replace(/^www\./u, '')
  if (!videoHosts.has(host)) return
  const id = getVideoId(address, host)
  if (!videoId.test(id)) return
  return { address: address.href, frame: `${playerOrigin}/embed/${id}`, isVideo: true }
}

export function readPage(source: string): WebEmbed | undefined {
  const match = /^<iframe\s+src\s*=\s*(?:"([^"<>]+)"|'([^'<>]+)')\s*>\s*<\/iframe>$/iu.exec(
    source.trim(),
  )
  const value = match?.[1] ?? match?.[2]
  if (!value) return
  const address = getAddress(value.replaceAll('&amp;', '&'))
  if (!address) return
  const video = readVideo(address.href)
  if (video) return video
  if (videoHosts.has(address.hostname.replace(/^www\./u, ''))) return
  return { address: address.href, frame: address.href, isVideo: false }
}
