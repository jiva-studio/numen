import { reportFailure, runInBackground } from '@numen/ui'
import type { DevicePreferences } from '@/shared/api/devicePreferences'

/**
 * The chat of the last message sent on this phone in one vault, kept across restarts. `read` resolves to an empty id
 * when there is none.
 */
export interface LastChat {
  readonly read: () => Promise<string>
  readonly remember: (chatId: string) => void
  readonly forget: () => void
}

async function readStoredChatId(storage: DevicePreferences, key: string): Promise<string> {
  try {
    return (await storage.getItem(key)) ?? ''
  } catch (error) {
    reportFailure(error)
    return ''
  }
}

export function createLastChat(vaultId: string, storage: DevicePreferences): LastChat {
  const key = `numen.last-chat.${vaultId}`
  const stored = readStoredChatId(storage, key)
  let current: string | undefined

  function save(chatId: string): void {
    current = chatId
    runInBackground(
      stored.then(() => storage.setItem(key, chatId)),
      reportFailure,
    )
  }

  return {
    read: async () => {
      const saved = await stored
      return current ?? saved
    },
    remember: save,
    forget: () => save(''),
  }
}
