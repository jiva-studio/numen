/**
 * The chrome of a desktop window: the panes and their tabs, the command
 * palette, and the status bar.
 */
import './styles.css'
// The package marks only stylesheets as side effects, so the frame's stylesheets are imported by the
// entry, which every window loads, and not by the module of the frame's sizes.
import './features/window-frame/tokens/frame.css'
import './features/window-frame/ui/windowFrame.css'

export { WorkspaceLayout } from './features/workspace'
export { closeTab, openTab, openTabAdjacent } from './features/workspace'

/** For arranging without drawing, or reading a gesture without this renderer. */
export { branch, createPane } from './features/workspace'
export { findPane, getPanes, getTabPaneRect } from './features/workspace'
export type { Tab, TabMenu, Workspace } from './features/workspace'

/** The theme, the mode and the sizes a window is drawn at. */
export {
  createAppearanceOutput,
  createWindowAppearance,
  INTERFACE_SCALE,
  MODES,
  TEXT_SCALE,
} from './features/appearance'
export type {
  AppearanceWords,
  Mode,
  Theme,
  ThemeSource,
  WindowAppearance,
} from './features/appearance'

export { Palette } from './features/palette'
export { getCommandKeyChord } from './features/palette'
export type {
  ActionWords,
  PaletteItem,
  PaletteGroup,
  PaletteMultiProps,
  PaletteWords,
} from './features/palette'

/** One list of notices for a window, given by the parts it hosts. */
export { createNoticeQueue, type NoticeQueue } from './features/notices'

/** The screen a window opens on, and the letter a vault on it is opened by. */
export { WelcomePage, getVaultForKey } from './features/welcome'
export type { CloudVaultRow, VaultRow, WelcomeAction } from './features/welcome'

/** The frame of the desktop window a page is drawn in, as both windows read it. */
export { useWindowFrame } from './features/window-frame'
export type { WindowFrame, WindowPlatform } from './features/window-frame'
/** Who draws the scroll bars of the window, from the setting and the platform, marked on the root of the page. */
export { followScrollBars } from './features/window-frame'

/** The errors of a window that nothing handles, recorded in the application log. */
export { recordUncaughtErrors } from './features/uncaught-errors'

/** The window's own behaviour in a webview with no address bar: external links go to the system browser, and the webview's menu is refused. */
export { interceptExternalLinks } from './features/external-links'
export { refuseBrowserMenu } from './features/browser-menu'
