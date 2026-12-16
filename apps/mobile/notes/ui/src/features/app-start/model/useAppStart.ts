import { onMounted, shallowRef } from 'vue'
import { formatError } from '@/shared/api/errors'

/**
 * Runs `start` once on mount and tracks the resolved value, whether startup is still in flight,
 * and any formatted startup failure.
 */
export function useAppStart<T>(start: () => Promise<T>) {
  const value = shallowRef<T | null>(null)
  const errorMessage = shallowRef('')
  const isStarting = shallowRef(true)

  function clearError(): void {
    errorMessage.value = ''
  }

  onMounted(async () => {
    try {
      value.value = await start()
    } catch (why) {
      errorMessage.value = formatError(why)
    } finally {
      isStarting.value = false
    }
  })

  return { value, errorMessage, isStarting, clearError }
}
