import type { Keyboard } from '@/shared/api/keyboard'

/** A keyboard a test raises to a height and lowers again. */
export function createManualKeyboard(start = 0) {
  let inset = start
  const watchers = new Set<() => void>()
  const keyboard: Keyboard = {
    getInset: () => inset,
    watch: (run) => {
      watchers.add(run)
      return () => watchers.delete(run)
    },
  }
  return {
    keyboard,
    raise: (height: number): void => {
      inset = height
      for (const run of watchers) run()
    },
    isWatched: (): boolean => watchers.size > 0,
  }
}
