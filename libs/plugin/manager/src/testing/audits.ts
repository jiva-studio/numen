import type { PluginAudit } from '../plugins'

/** An audit of version `version` that passed with nothing found, with what a test cares about over it. */
export function createMockAudit(
  version: string,
  overrides: Partial<PluginAudit> = {},
): PluginAudit {
  return {
    version,
    commit: '4f0c2a9e1b',
    auditedAt: '2026-12-05T10:00:00Z',
    status: 'pass',
    reviewer: 'Example Model',
    summary: 'Reads the notes of the vault and opens no network connection.',
    charsRead: 4000,
    charsTotal: 4000,
    findings: [],
    ...overrides,
  }
}
