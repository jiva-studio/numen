/**
 * The plugins that run, in the terms of the windows.
 */
import type { Client } from '@connectrpc/connect'
import {
  HealthSeverity,
  type PluginLeaseHolder,
  type PluginProcess as PluginProcessMessage,
  type PluginProcessService,
} from '@numen/protocol'

/**
 * A plugin that runs. Times are milliseconds since the Unix epoch; `idleStopTime` is absent while
 * the plugin holds a lease. `params` are the values of the parameters of `healthText`.
 */
export interface PluginProcess {
  readonly details: readonly { readonly label: string; readonly value: string }[]
  readonly pluginId: string
  readonly pluginName: string
  readonly startTime: number
  readonly lastUseTime: number
  readonly leaseCount: number
  readonly isInProcess: boolean
  readonly idleStopTime?: number
  readonly health: 'ok' | 'warning' | 'error'
  readonly healthText: string
  readonly params: Readonly<Record<string, string>>
  readonly startedBy: LeaseHolder
  readonly holders: readonly LeaseHolder[]
}

/** Who holds a lease on a plugin that runs and why, with the values of the parameters of the reason. */
export interface LeaseHolder {
  readonly requester: string
  readonly reason: string
  readonly params: Readonly<Record<string, string>>
}

/** The calls of PluginProcessService a window makes about the plugins that run. */
export type ProcessRpc = Pick<Client<typeof PluginProcessService>, 'watchPluginProcesses'>

/** The plugins that run, with the time of the core when it took the list. */
export interface PluginProcessList {
  readonly time: number
  readonly processes: readonly PluginProcess[]
}

/** The plugins that run, as a window watches them. */
export interface ProcessClient {
  /** The plugins that run until the signal aborts: at once and again on every change. */
  watchProcesses(signal: AbortSignal): AsyncGenerator<PluginProcessList>
}

const HEALTH: Readonly<Partial<Record<HealthSeverity, PluginProcess['health']>>> = {
  [HealthSeverity.WARNING]: 'warning',
  [HealthSeverity.ERROR]: 'error',
}

const readHolder = (holder: PluginLeaseHolder | undefined): LeaseHolder => ({
  requester: holder?.requester ?? '',
  reason: holder?.reason ?? '',
  params: { ...holder?.params },
})

const readProcess = (one: PluginProcessMessage): PluginProcess => ({
  details: one.details.map(({ label, value }) => ({ label, value })),
  pluginId: one.pluginId,
  pluginName: one.pluginName,
  startTime: Number(one.startTimeUnixMs),
  lastUseTime: Number(one.lastUseTimeUnixMs),
  leaseCount: one.leaseCount,
  isInProcess: one.isInProcess,
  ...(one.idleStopTimeUnixMs > 0n && { idleStopTime: Number(one.idleStopTimeUnixMs) }),
  health: HEALTH[one.health] ?? 'ok',
  healthText: one.healthText,
  params: { ...one.params },
  startedBy: readHolder(one.startedBy),
  holders: one.holders.map(readHolder),
})

/** The plugins that run over the plugin service. */
export function createProcessClient(rpc: ProcessRpc): ProcessClient {
  return {
    watchProcesses: async function* (signal) {
      for await (const update of rpc.watchPluginProcesses({}, { signal })) {
        yield { time: Number(update.timeUnixMs), processes: update.processes.map(readProcess) }
      }
    },
  }
}
