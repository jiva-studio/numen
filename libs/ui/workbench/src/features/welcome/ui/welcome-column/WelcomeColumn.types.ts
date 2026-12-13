import type { CloudVaultRow, FooterEntry, VaultRow, WelcomeAction } from '../../model/welcome'

export interface WelcomeColumnProps {
  name: string
  ways?: readonly WelcomeAction[]
  vaults: readonly VaultRow[]
  heading: string
  footer?: FooterEntry | null
  cloud?: readonly CloudVaultRow[]
  cloudHeading?: string
}
