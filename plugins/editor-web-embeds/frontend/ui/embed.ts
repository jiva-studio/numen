import type { WebEmbed } from '../lib/address'
import { t } from '../lib/t'

type OpenLink = (address: string) => Promise<boolean>

function createLink(element: HTMLElement, address: string, open: OpenLink) {
  const link = element.ownerDocument.createElement('a')
  link.textContent = t('embed.open')
  link.href = address
  link.style.color = 'inherit'
  link.addEventListener('click', (event) => {
    event.preventDefault()
    event.stopPropagation()
    open(address)
      .then((ok) => {
        if (!ok) link.textContent = t('embed.openFailed')
      })
      .catch(() => {
        link.textContent = t('embed.openFailed')
      })
  })
  return link
}

function createFrame(element: HTMLElement, embed: WebEmbed) {
  const frame = element.ownerDocument.createElement('iframe')
  frame.title = embed.isVideo ? t('embed.video') : new URL(embed.address).hostname
  frame.loading = 'lazy'
  frame.setAttribute(
    'referrerpolicy',
    embed.isVideo ? 'strict-origin-when-cross-origin' : 'no-referrer',
  )
  frame.setAttribute('sandbox', 'allow-scripts allow-same-origin allow-presentation')
  if (embed.isVideo) frame.allow = 'fullscreen; picture-in-picture; encrypted-media'
  frame.style.display = 'block'
  frame.style.width = '100%'
  frame.style.minHeight = '200px'
  frame.style.aspectRatio = '16 / 9'
  frame.style.border = 'none'
  frame.src = embed.frame
  return frame
}

export function renderEmbed(
  element: HTMLElement,
  embed: WebEmbed,
  origins: readonly string[],
  open: OpenLink,
): void {
  const origin = new URL(embed.frame).origin
  const link = createLink(element, embed.address, open)
  const caption = element.ownerDocument.createElement('div')
  caption.textContent = new URL(embed.address).hostname + ' · '
  caption.style.overflowWrap = 'anywhere'
  caption.append(link)
  element.classList.add('cm-web-embed')
  element.append(caption)
  if (origins.includes(origin)) element.append(createFrame(element, embed))
  else caption.prepend(t('embed.unavailable') + ' ')
}
