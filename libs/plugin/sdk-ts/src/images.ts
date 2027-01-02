const imageTypes = new Map([
  ['png', 'image/png'],
  ['jpeg', 'image/jpeg'],
  ['jpg', 'image/jpeg'],
  ['gif', 'image/gif'],
  ['webp', 'image/webp'],
  ['svg', 'image/svg+xml'],
  ['avif', 'image/avif'],
  ['bmp', 'image/bmp'],
  ['ico', 'image/x-icon'],
  ['tiff', 'image/tiff'],
  ['tif', 'image/tiff'],
  ['heic', 'image/heic'],
  ['heif', 'image/heif'],
])

export function getImageType(path: string): string | undefined {
  const dot = path.lastIndexOf('.')
  return dot < 0 ? undefined : imageTypes.get(path.slice(dot + 1).toLowerCase())
}

export function getImageExtension(type: string): string | undefined {
  return [...imageTypes].find(([, mime]) => mime === type)?.[0]
}

export function getWikiImagePath(source: string): string | undefined {
  const match = /^!?\[\[([^\][\n]+)\]\]$/u.exec(source)
  const path = match?.[1]?.split(/[|#]/u)[0]?.trim()
  return path && getImageType(path) ? path : undefined
}
