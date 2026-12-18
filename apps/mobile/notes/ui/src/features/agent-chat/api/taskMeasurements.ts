import { getMonotonicNow } from '@numen/ui'

interface ToolStart {
  readonly time: number
  readonly isWrite: boolean
}

interface Interval {
  readonly start: number
  readonly end: number
}

/** Measures the ACP events the phone receives during one request. */
export function createTaskMeasurements() {
  const requestAt = getMonotonicNow()
  const activeTools = new Map<string, ToolStart>()
  let firstToolAt: number | undefined
  let lastToolAt: number | undefined
  let firstWrite: Interval | undefined
  let postToolText: Interval | undefined

  return {
    startTool(toolId: string, isWrite: boolean): void {
      if (activeTools.has(toolId)) return
      const time = getMonotonicNow()
      firstToolAt ??= time
      activeTools.set(toolId, { time, isWrite })
    },
    finishTool(toolId: string, isSuccessful: boolean): void {
      const tool = activeTools.get(toolId)
      if (!tool) return
      activeTools.delete(toolId)
      lastToolAt = getMonotonicNow()
      if (tool.isWrite && isSuccessful) firstWrite ??= { start: tool.time, end: lastToolAt }
    },
    receiveText(): void {
      if (!firstWrite || lastToolAt === undefined || postToolText) return
      postToolText = { start: lastToolAt, end: getMonotonicNow() }
    },
    publish(): void {
      recordMeasure('request-first-tool', requestAt, firstToolAt)
      recordMeasure('request-first-write', requestAt, firstWrite?.end)
      recordMeasure('first-write-duration', firstWrite?.start, firstWrite?.end)
      recordMeasure('post-tool-first-text', postToolText?.start, postToolText?.end)
    },
  }
}

function recordMeasure(phase: string, start: number | undefined, end: number | undefined): void {
  const name = `numen.agent.${phase}`
  performance.clearMeasures(name)
  if (start !== undefined && end !== undefined) performance.measure(name, { start, end })
}
