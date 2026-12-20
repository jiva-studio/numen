// Stryker disable StringLiteral: interface copy that code never compares
/** User-facing strings of the Logs plugin. */
export const WORDS = {
  title: 'Logs',
  levelsLabel: 'Show levels',
  searchPlaceholder: 'Filter by message…',
  searchLabel: 'Search log messages',
  levelDebug: 'Debug',
  levelInfo: 'Info',
  levelWarning: 'Warning',
  levelError: 'Error',
  empty: 'No log entries match the current filter.',
  loading: 'Loading log entries…',
  unavailable: 'Application logs are not available in this window.',
  noProperties: 'No properties',
} as const
