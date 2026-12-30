import { reportFailure, runInBackground } from '@numen/ui'
import type { DevicePreferences } from '@/shared/api/devicePreferences'

/**
 * The chat of the last message sent on this phone in one vault, kept across restarts. `read` resolves to an empty id
 * when there is none. `replace` leaves a chat remembered since, and a chat forgotten since, as they are.
 */
export interface LastChat {
  readonly read: () => Promise<string>
  readonly remember: (chatId: string) => void
  readonly replace: (previousId: string, chatId: string) => void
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
    replace: (previousId, chatId) => {
      if (current === previousId) save(chatId)
    },
    forget: () => save(''),
  }
}
