/** The language setting of the application, as the palette writes it. */
import type { WindowClients } from '@/shared/api/clients'
import { formatError } from '@/shared/api/errors'

/** Writes the chosen language; the answer is what went wrong, empty when it was written. */
export type LanguageWriter = (choice: string) => Promise<string>

export const createLanguageWriter =
  (settings: Pick<WindowClients['settingsService'], 'writeSettings'>): LanguageWriter =>
  (choice) =>
    settings
      .writeSettings({
        settings: [{ keyPath: ['app', 'appearance', 'language'], value: JSON.stringify(choice) }],
      })
      .then(() => '')
      .catch((error: unknown) => formatError(error))
