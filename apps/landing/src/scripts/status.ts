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

interface StatusFeed {
  updated: string
  services: readonly StatusService[]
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

/** Reads the feed named by the grid's data-feed and fills each card by its data-card name. */
export async function initStatusCards(): Promise<void> {
  const grid = document.getElementById('status-cards')
  const url = grid?.dataset['feed']
  if (!grid || !url) return
  const feed = await fetchFeed(url)
  for (const card of grid.querySelectorAll<HTMLElement>('[data-card]')) {
    const service = feed?.services.find((one) => one.name === card.dataset['card'])
    if (!feed) setMessage(card, 'Status unavailable')
    else if (!service) setMessage(card, 'No data')
    else fillCard(card, service, feed.updated)
  }
}
