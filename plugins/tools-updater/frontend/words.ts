// Stryker disable StringLiteral: interface copy that code never compares
/** Words used across the updater frontend. */
export const WORDS = {
  title: 'Update available',
  available: 'Update available',
  running: 'You run',
  clickToDownload: 'Click to download.',
  close: 'Close update popover',
  download: 'Download',
  releaseNotes: 'Release notes',
  dismiss: 'Dismiss',
  windowsMessage: 'Download the new version to update Numen.',
  darwinMessage: 'Download the new version to update Numen.',
  linuxMessage: 'Download the new version, or update through your package manager.',
  releasedOn: 'Released on',
  version: (version: string) => `v${version}`,
  missingAddress:
    'The Custom channel needs a release feed address. Set it in the settings of Update Notifier.',
} as const
