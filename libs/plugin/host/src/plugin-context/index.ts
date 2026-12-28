/** The context each plugin receives: its services over the host, each call checked against the permissions of its manifest. */
export { createPluginParts, type HostedParts } from './context'
export { requireMountAccess } from './guards/viewPermissions'
export type {
  ContextEventHost,
  ContextRegistrationHost,
  ContextSettingHost,
  ContextUiHost,
  ContextViewHost,
  ContextWorkHost,
  PluginContextHost,
  WindowBuffers,
} from './contextHostTypes'
