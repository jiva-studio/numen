import { onMounted, shallowRef } from 'vue'
import { formatError } from '@/shared/api/errors'

/** Runs `start` once on mount and tracks the resolved value and any formatted startup failure. */
export function useAppStart<T>(start: () => Promise<T>) {
  const value = shallowRef<T | null>(null)
  const errorMessage = shallowRef('')

  onMounted(async () => {
    try {
      value.value = await start()
    } catch (why) {
      errorMessage.value = formatError(why)
    }
  })

  return { value, errorMessage }
}
