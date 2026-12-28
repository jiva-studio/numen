/**
 * The rows of the popover: one line per running plugin with whether it is in use, its name, the
 * worst health item of an unhealthy plugin and the time until an idle plugin stops, and the rest in
 * the tooltips.
 */
import type { LeaseHolder, PluginProcess } from '../types'
import { t } from './t'
import { formatDuration } from './format'

/**
 * One line of the popover. `isInUse` is true while the plugin holds calls, streams or tasks;
 * `status` is `In use` or `Idle`. `healthText` is empty while the plugin is healthy. `countdown` is
 * `2m 02s` until an idle plugin stops, `stopping` once that time has passed, and empty for a plugin
 * in use; `countdownHint` is its tooltip. `title` is the tooltip of the line: the id, how long the
 * plugin has run, and where it runs. `startedBy` is who started the plugin and why, and `holders` who holds
 * it now and why, one line per lease.
 */
export interface Row {
  readonly id: string
  readonly name: string
  readonly isInUse: boolean
  readonly status: string
  readonly health: PluginProcess['health']
  readonly healthText: string
  readonly isInCore: boolean
  readonly countdown: string
  readonly countdownHint: string
  readonly title: string
  readonly startedBy: string
  readonly holders: readonly string[]
}

interface Countdown {
  readonly countdown: string
  readonly countdownHint: string
}

const NO_COUNTDOWN: Countdown = { countdown: '', countdownHint: '' }

function getCountdown(one: PluginProcess, now: number): Countdown {
  if (one.leaseCount > 0 || one.idleStopTime === undefined) return NO_COUNTDOWN
  const left = one.idleStopTime - now
  if (left <= 0) return { countdown: t('plugin.stopping'), countdownHint: t('plugin.stoppingHint') }
  const countdown = formatDuration(left)
  const idle = formatDuration(now - one.lastUseTime)
  return { countdown, countdownHint: t('plugin.stopsIn', { left: countdown, idle }) }
}

function formatHolder(holder: LeaseHolder): string {
  const requester = holder.requester || t('plugin.unknownHolder')
  return holder.reason ? `${requester} · ${holder.reason}` : requester
}

/** The row of one plugin at the moment `now`, in milliseconds since the Unix epoch. */
export function getRow(one: PluginProcess, now: number): Row {
  const isInUse = one.leaseCount > 0
  const duration = formatDuration(now - one.startTime)
  const title = [one.pluginId, t('plugin.runningFor', { duration })]
  if (one.isInProcess) title.push(t('plugin.inCoreHint'))
  return {
    id: one.pluginId,
    name: one.pluginName || one.pluginId,
    isInUse,
    status: isInUse ? t('plugin.inUse') : t('plugin.idle'),
    health: one.health,
    healthText: one.health === 'ok' ? '' : one.healthText,
    isInCore: one.isInProcess,
    ...getCountdown(one, now),
    title: title.join('\n'),
    startedBy: formatHolder(one.startedBy),
    holders: one.holders.map(formatHolder),
  }
}
