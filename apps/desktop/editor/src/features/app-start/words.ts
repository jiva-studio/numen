// Stryker disable StringLiteral: interface copy
export const WORDS = {
  loadFailed: (message: string): string => `Could not load the workspace: ${message}.`,
  retry: 'Retry',
}
