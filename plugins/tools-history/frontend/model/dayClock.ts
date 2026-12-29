/** The time the days of the History page are named at, set again at each local midnight. */
import { shallowRef } from 'vue'
import { getNow } from '@numen/ui'

export function createDayClock() {
  const now = shallowRef(getNow())
  let timer: ReturnType<typeof setTimeout> | undefined

  const stop = (): void => clearTimeout(timer)
  const start = (): void => {
    stop()
    now.value = getNow()
    timer = setTimeout(start, new Date(now.value).setHours(24, 0, 0, 0) - now.value)
  }

  return { now, start, stop }
}
