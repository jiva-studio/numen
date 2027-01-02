/**
 * The native half of the application: the NumenCore plugin of Capacitor, which starts the core, asks for the screen
 * lock of the phone before the recovery words are shown, hands text to the share sheet and the clipboard, opens a
 * file in another app of the phone, and passes the back of Android on. In a
 * desktop browser under `npm run dev` the dev core replaces it; a release build has no such code.
 */
import { registerPlugin, type PermissionState, type PluginListenerHandle } from '@capacitor/core'

/** The code the native plugin rejects `openFile` with when no app of the phone shows the file. */
export const NO_APP = 'no-app'

/** The code the native plugin rejects `checkScreenLock` with when the person canceled it. */
export const SCREEN_LOCK_CANCELED = 'screen-lock-canceled'

export interface NumenCorePlugin {
  start(): Promise<{
    port: number
    dir: string
    token: string
    syncService: string
    accountService: string
    computeService: string
    chatHistoryService: string
    termsUrl: string
    privacyUrl: string
    computePrivacyUrl: string
    subscriptionsUrl: string
    appVersion: string
  }>
  /**
   * Resolves once the screen lock passed, at once on a phone with none, and rejects when it did not pass, with
   * `SCREEN_LOCK_CANCELED` when the person canceled it. Android shows `title` and `description`, iOS `description` alone.
   */
  checkScreenLock(request: { title: string; description: string }): Promise<void>
  shareText(request: { text: string }): Promise<void>
  copyText(request: { text: string }): Promise<void>
  /** Copies the text marked sensitive; `label` is the name Android knows the clip by. */
  copySensitiveText(request: { text: string; label: string }): Promise<void>
  /** Shows the file at the absolute `path` in the app of the phone for its kind; rejects with `NO_APP` when none takes it. */
  openFile(request: { path: string }): Promise<void>
  /** Reads the permission for the microphone without a question of the system: `prompt` until the system asked for it. */
  checkPermissions(): Promise<{ microphone: PermissionState }>
  /** Starts a recording; the system asks for the microphone first when it has to. */
  openAudio(): Promise<{ sourceId: string }>
  closeAudio(request: { sourceId: string; shouldDiscard: boolean }): Promise<void>
  /** Puts the app behind the one the person used before, still running. */
  moveToBackground(): Promise<void>
  /** Draws the bars of Android dark or light, or as the phone is set for `system`. */
  setDarkMode(request: { mode: 'system' | 'light' | 'dark' }): Promise<void>
  /** Sent for each back of Android. While the page listens, the app does nothing else with it. */
  addListener(event: 'back', listener: () => void): Promise<PluginListenerHandle>
  addListener(
    event: 'microphoneError',
    listener: (event: { sourceId: string }) => void,
  ): Promise<PluginListenerHandle>
  /** Sends the loudness of an open microphone, from 0 to 1. */
  addListener(
    event: 'microphoneLevel',
    listener: (event: { sourceId: string; level: number }) => void,
  ): Promise<PluginListenerHandle>
}

export const NumenCore = registerPlugin<NumenCorePlugin>('NumenCore', {
  web: import.meta.env.DEV
    ? () => import('./numenCoreDev').then((dev) => dev.createDevNumenCore())
    : undefined,
})
