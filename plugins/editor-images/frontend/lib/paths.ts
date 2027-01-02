import { asFailure, asValue, getImageExtension, getImageType, type Result } from '@numen/plugin-sdk'

export function getFolder(path: string): string {
  return path.slice(0, Math.max(0, path.lastIndexOf('/')))
}

function resolveSegments(note: string, path: string): Result<string, 'invalid'> {
  const parts = path.startsWith('/') ? [] : note.split('/').slice(0, -1)
  for (const segment of path.split('/')) {
    if (!segment || segment === '.') continue
    if (segment === '..') {
      if (!parts.pop()) return asFailure('invalid')
    } else {
      parts.push(segment)
    }
  }
  return parts.length ? asValue(parts.join('/')) : asFailure('invalid')
}

export function resolvePath(note: string, address: string): Result<string, 'invalid'> {
  const raw = address.split(/[?#]/u)[0] ?? ''
  let path: string
  try {
    path = decodeURIComponent(raw)
  } catch {
    return asFailure('invalid')
  }
  if (!path || path.includes('\0') || /[\\:]/u.test(path) || path.startsWith('//')) {
    return asFailure('invalid')
  }
  return resolveSegments(note, path)
}

export function createLink(name: string): string {
  const label = name.replace(/[\\[\]]/gu, '\\$&')
  const address = encodeURIComponent(name).replace(/[()]/gu, (char) =>
    char === '(' ? '%28' : '%29',
  )
  return `![${label}](${address})`
}

export function createName(name: string, type: string): string {
  const safe = Array.from(name, (char) => (char.charCodeAt(0) < 32 ? '-' : char))
    .join('')
    .replace(/[\\/:*?"<>|]/gu, '-')
    .trim()
  const suffix = getImageExtension(type) ?? 'png'
  return safe && getImageType(safe) ? safe : `image.${suffix}`
}

export function getNumberedName(file: string, attempt: number): string {
  const dot = file.lastIndexOf('.')
  return attempt <= 1 ? file : `${file.slice(0, dot)}-${attempt}${file.slice(dot)}`
}
