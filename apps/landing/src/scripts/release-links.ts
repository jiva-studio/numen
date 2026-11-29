import { getShelfBase, type Shelf as Channel } from '../components/page/site'
import { EN } from './i18n-en'

interface Shelf {
  version?: string
  build?: number
  commit?: string
  released?: string
  files?: readonly { name: string; url: string; size: number }[]
}

const answers = new Map<Channel, Promise<Shelf | null>>()

function fetchShelf(channel: Channel): Promise<Shelf | null> {
  const known = answers.get(channel)
  if (known) return known
  const answer = (async () => {
    try {
      const base = getShelfBase(import.meta.env.PUBLIC_NUMEN_DOWNLOADS_BASE, channel)
      const reply = await fetch(new URL('latest.json', `${base}/`), { cache: 'no-cache' })
      return reply.ok ? ((await reply.json()) as Shelf) : null
    } catch {
      return null
    }
  })()
  answers.set(channel, answer)
  return answer
}

function describeVersion(shelf: Shelf & { version: string }): string {
  const day = new Date(shelf.released ?? '')
  const when = Number.isNaN(day.valueOf())
    ? ''
    : ` — ${day.toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric' })}`
  const commit = shelf.commit ? `, ${shelf.commit}` : ''
  const which = shelf.build ? ` (build ${shelf.build}${commit})` : ''
  return `Version ${shelf.version}${which}${when}`
}

function rememberRow(row: HTMLElement): void {
  const link = row.querySelector<HTMLAnchorElement>('.builds__link')
  const weight = row.querySelector('.builds__size')
  row.dataset['stableHref'] ??= link?.getAttribute('href') ?? ''
  row.dataset['stableSize'] ??= weight?.textContent ?? ''
}

function restoreRow(row: HTMLElement): void {
  const link = row.querySelector<HTMLAnchorElement>('.builds__link')
  const weight = row.querySelector('.builds__size')
  row.hidden = false
  if (link) link.setAttribute('href', row.dataset['stableHref'] ?? '')
  if (weight) weight.textContent = row.dataset['stableSize'] ?? ''
}

function updateRow(row: HTMLElement, shelf: Shelf): void {
  const file = shelf.files?.find((one) => one.name === row.dataset['file'])
  row.hidden = !file?.url
  if (!file?.url) return
  const link = row.querySelector<HTMLAnchorElement>('.builds__link')
  if (link) link.href = file.url
  const weight = row.querySelector('.builds__size')
  if (weight && file.size) weight.textContent = `${Math.round(file.size / 1e6)} MB`
}

function writeNote(text: string): void {
  const note = document.querySelector('.version-note')
  if (!note) return
  note.textContent = text
  note.toggleAttribute('hidden', text === '')
}

function showMissingShelf(rows: readonly HTMLElement[], channel: Channel): void {
  const isNightly = channel === 'nightly'
  for (const row of rows) {
    if (isNightly) row.hidden = true
    else restoreRow(row)
  }
  writeNote(isNightly ? (EN['download_no_nightly'] ?? '') : '')
}

let shownChannel: Channel = 'latest'

async function showChannel(channel: Channel): Promise<void> {
  shownChannel = channel
  for (const button of document.querySelectorAll<HTMLButtonElement>('.channels button')) {
    button.setAttribute('aria-pressed', String(button.dataset['channel'] === channel))
  }
  const rows = [...document.querySelectorAll<HTMLElement>('.builds tr[data-file]')]
  for (const row of rows) rememberRow(row)
  const shelf = await fetchShelf(channel)
  if (shownChannel !== channel) return
  if (!shelf) {
    showMissingShelf(rows, channel)
    return
  }
  for (const row of rows) updateRow(row, shelf)
  writeNote(shelf.version ? describeVersion({ ...shelf, version: shelf.version }) : '')
}

/** Points the download links at the latest release, and at the newest nightly build when asked to. */
export async function initReleaseLinks(): Promise<void> {
  if (document.querySelector('.builds tr[data-file]') === null) return
  for (const button of document.querySelectorAll<HTMLButtonElement>('.channels button')) {
    button.addEventListener('click', () => {
      showChannel(button.dataset['channel'] === 'nightly' ? 'nightly' : 'latest').catch(() => undefined)
    })
  }
  await showChannel('latest')
}
