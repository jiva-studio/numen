/**
 * Fills the cards of the status page from the status feed. A feed service fills the card whose
 * data-card is its name; `days` holds 90 daily uptime percentages, oldest first.
 */

type ServiceStatus = 'up' | 'down' | 'paused'

export interface StatusService {
  group: string
  name: string
  status: ServiceStatus
  uptime90: number | null
  responseMs: number | null
  days: readonly (number | null)[]
}

export interface StatusIncident {
  name: string
  started: string
  durationSec: number | null
  reason: string | null
  ongoing: boolean
}

interface StatusFeed {
  updated: string
  services: readonly StatusService[]
  incidents?: unknown
}

type BarState = 'up' | 'bad' | 'none'

const DAY_MS = 86_400_000
const HEALTHY_DAY_PERCENT = 99.9
const CHIP_TEXT: Record<ServiceStatus, string> = { up: 'Healthy', down: 'Unhealthy', paused: 'Paused' }

/** A percentage floored to two decimals, so an uptime below 100 never reads 100. */
export function formatUptime(percent: number | null): string {
  if (percent === null) return 'no data'
  if (percent >= 100) return '100%'
  const hundredths = Math.min(9999, Math.floor(Math.round(percent * 1e6) / 1e4))
  return `${(hundredths / 100).toFixed(2)}%`
}

/** How a day's bar is drawn: green, rust below 99.9 %, or empty before the monitor existed. */
export function getBarState(percent: number | null): BarState {
  if (percent === null) return 'none'
  return percent < HEALTHY_DAY_PERCENT ? 'bad' : 'up'
}

/** The tooltip of bar `index` of `count`, the last bar being the UTC day of `updated`. */
export function getDayLabel(updated: string, index: number, count: number, percent: number | null): string {
  const day = new Date(Date.parse(updated) - (count - 1 - index) * DAY_MS)
  const date = day.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' })
  return `${date}: ${formatUptime(percent)}`
}

/** The middle of a card's footer: the 90-day uptime and the latest response time. */
export function getSummary(service: StatusService): { uptime: string; response: string } {
  return {
    uptime: formatUptime(service.uptime90),
    response: service.responseMs === null ? '' : ` · ${service.responseMs} ms`,
  }
}

function isNumberOrNull(value: unknown): boolean {
  return value === null || typeof value === 'number'
}

function isStatusService(value: unknown): value is StatusService {
  if (typeof value !== 'object' || value === null) return false
  const service = value as Record<string, unknown>
  return (
    typeof service['name'] === 'string' &&
    typeof service['status'] === 'string' &&
    Object.hasOwn(CHIP_TEXT, service['status']) &&
    isNumberOrNull(service['uptime90']) &&
    isNumberOrNull(service['responseMs']) &&
    Array.isArray(service['days']) &&
    service['days'].every(isNumberOrNull)
  )
}

function isStatusIncident(value: unknown): value is StatusIncident {
  if (typeof value !== 'object' || value === null) return false
  const incident = value as Record<string, unknown>
  return (
    typeof incident['name'] === 'string' &&
    typeof incident['started'] === 'string' &&
    !Number.isNaN(Date.parse(incident['started'])) &&
    isNumberOrNull(incident['durationSec']) &&
    (incident['reason'] === null || typeof incident['reason'] === 'string') &&
    typeof incident['ongoing'] === 'boolean'
  )
}

/** Whether a parsed feed has the shape the cards read. */
export function isStatusFeed(value: unknown): value is StatusFeed {
  if (typeof value !== 'object' || value === null) return false
  const feed = value as Record<string, unknown>
  return (
    typeof feed['updated'] === 'string' &&
    !Number.isNaN(Date.parse(feed['updated'])) &&
    Array.isArray(feed['services']) &&
    feed['services'].every(isStatusService)
  )
}

/** The incidents of a feed, or null when absent or of another shape. */
export function getIncidents(feed: StatusFeed | null): readonly StatusIncident[] | null {
  const incidents: unknown = feed?.incidents
  if (!Array.isArray(incidents)) return null
  const items: readonly unknown[] = incidents
  return items.every(isStatusIncident) ? items : null
}

export interface Headline {
  tone: 'up' | 'down' | 'unknown'
  text: string
  accent: string
}

/** The page heading: every service up, the names of those down, or no feed. */
export function getHeadline(feed: StatusFeed | null): Headline {
  if (!feed) return { tone: 'unknown', text: 'Status', accent: 'unavailable.' }
  const down = feed.services.filter((service) => service.status === 'down').map((service) => service.name)
  if (down.length === 0) return { tone: 'up', text: 'All systems', accent: 'operational.' }
  const names = down.length === 1 ? down[0] : `${down.slice(0, -1).join(', ')} and ${down.at(-1)}`
  return { tone: 'down', text: `${names} ${down.length === 1 ? 'is' : 'are'}`, accent: 'down.' }
}

/** The line under the heading, with the time of the feed in the reader's clock. */
export function getUpdatedLine(feed: StatusFeed | null, locale?: string): string {
  if (!feed) return 'Try again in a minute.'
  const time = new Date(feed.updated).toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' })
  return `Updated at ${time}`
}

function fillHead(feed: StatusFeed | null): void {
  const head = document.getElementById('status-head')
  const title = head?.querySelector('.st-headline')
  if (!head || !title) return
  const headline = getHeadline(feed)
  const accent = document.createElement('em')
  accent.textContent = headline.accent
  title.replaceChildren(`${headline.text} `, accent)
  head.dataset['tone'] = headline.tone
  const line = head.querySelector('.st-updated')
  if (line) line.textContent = getUpdatedLine(feed)
}

/** A duration in whole minutes, hours and days: under a minute reads 1 min. */
export function formatDuration(seconds: number | null): string {
  if (seconds === null) return ''
  const minutes = Math.max(1, Math.round(seconds / 60))
  if (minutes < 60) return `${minutes} min`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return minutes % 60 ? `${hours} h ${minutes % 60} min` : `${hours} h`
  const days = Math.floor(hours / 24)
  return hours % 24 ? `${days} d ${hours % 24} h` : `${days} d`
}

/** What happened: down for how long and why, or down now. */
export function getIncidentText(incident: StatusIncident): string {
  const lasted = formatDuration(incident.durationSec)
  const what = incident.ongoing ? `Down now${lasted ? `, for ${lasted}` : ''}` : `Down for ${lasted || 'a moment'}`
  return incident.reason ? `${what} · ${incident.reason}` : what
}

function createIncidentRow(incident: StatusIncident): HTMLLIElement {
  const row = document.createElement('li')
  row.className = incident.ongoing ? 'st-incident st-incident--ongoing' : 'st-incident'
  const cells: [string, string][] = [
    ['st-incident__name', incident.name],
    ['st-incident__what', getIncidentText(incident)],
    [
      'st-incident__when',
      new Date(incident.started).toLocaleString(undefined, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }),
    ],
  ]
  for (const [className, text] of cells) {
    const cell = document.createElement('span')
    cell.className = className
    cell.textContent = text
    row.append(cell)
  }
  return row
}

function createNoteRow(text: string): HTMLLIElement {
  const row = document.createElement('li')
  row.className = 'st-incident st-incident--note'
  row.textContent = text
  return row
}

function fillIncidents(feed: StatusFeed | null): void {
  const list = document.getElementById('status-incidents')
  if (!list) return
  const incidents = getIncidents(feed)
  if (!incidents) list.replaceChildren(createNoteRow('Not available.'))
  else if (incidents.length === 0) list.replaceChildren(createNoteRow('No incidents in the last 90 days.'))
  else list.replaceChildren(...incidents.map(createIncidentRow))
  document.getElementById('status-incidents-section')?.removeAttribute('hidden')
}

function setChip(card: Element, className: string, text: string): void {
  const chip = card.querySelector('.chip')
  if (!chip) return
  chip.className = `chip chip--${className}`
  chip.textContent = text
}

function setSummary(card: Element, uptime: string, response: string): void {
  const summary = card.querySelector('.st-card__summary')
  if (!summary) return
  const bold = document.createElement('b')
  bold.textContent = uptime
  summary.replaceChildren(bold, response)
}

function setMessage(card: Element, text: string): void {
  setChip(card, 'paused', 'Unknown')
  card.querySelector('.st-card__summary')?.replaceChildren(text)
}

function fillCard(card: Element, service: StatusService, updated: string): void {
  setChip(card, service.status, CHIP_TEXT[service.status])
  const bars = card.querySelectorAll('.bars i')
  bars.forEach((bar, index) => {
    const percent = service.days[index] ?? null
    bar.className = getBarState(percent)
    bar.setAttribute('title', getDayLabel(updated, index, bars.length, percent))
  })
  const summary = getSummary(service)
  setSummary(card, summary.uptime, summary.response)
}

async function fetchFeed(url: string): Promise<StatusFeed | null> {
  try {
    const reply = await fetch(url, { cache: 'no-cache' })
    if (!reply.ok) return null
    const feed: unknown = await reply.json()
    return isStatusFeed(feed) ? feed : null
  } catch {
    return null
  }
}

/** Reads the feed named by the cards' container data-feed and fills each card by its data-card name. */
export async function initStatusCards(): Promise<void> {
  const grid = document.getElementById('status-cards')
  const url = grid?.dataset['feed']
  if (!grid || !url) return
  const feed = await fetchFeed(url)
  fillHead(feed)
  fillIncidents(feed)
  for (const card of grid.querySelectorAll<HTMLElement>('[data-card]')) {
    const service = feed?.services.find((one) => one.name === card.dataset['card'])
    if (!feed) setMessage(card, 'Status unavailable')
    else if (!service) setMessage(card, 'No data')
    else fillCard(card, service, feed.updated)
  }
  grid.dataset['loaded'] = ''
}
