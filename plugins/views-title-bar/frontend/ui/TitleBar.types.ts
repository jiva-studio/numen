import type { AppInfo, CommandItem, SlotItem, VaultsState } from '@numen/plugin-sdk'
import type { ButtonsSetting } from '../lib/frame'
import type { VaultPosition } from '../lib/title'

export interface TitleBarProps {
  appName: string
  platform?: AppInfo['platform']
  buttons?: ButtonsSetting
  vaultPosition?: VaultPosition
  isMaximized?: boolean
  isFullscreen?: boolean
  vaults?: VaultsState
  commands?: readonly SlotItem[]
  status?: readonly SlotItem[]
  canCreateVault?: boolean
  listItems?: (command: string) => Promise<readonly CommandItem[]>
  reportError?: ((error: unknown) => void) | undefined
}
