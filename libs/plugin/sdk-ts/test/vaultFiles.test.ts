import { describe, expectTypeOf, it } from 'vitest'
import type { ErrorCode, Result } from '@numen/result'
import type { FileFailure, FileText, VaultFiles, VaultNotes } from '../src'

describe('a text file of the vault read and written whole', () => {
  it('is its text and the fingerprint of the file it was read from', () => {
    expectTypeOf<FileText>().toEqualTypeOf<{ readonly text: string; readonly at: string }>()
  })

  it('fails with a vault error, or as changed where the file is not the one of the baseline', () => {
    expectTypeOf<FileFailure>().toEqualTypeOf<ErrorCode | 'changed'>()
  })

  it('is read by its path', () => {
    expectTypeOf<VaultFiles['readText']>().toEqualTypeOf<
      (path: string) => Promise<Result<FileText, FileFailure>>
    >()
  })

  it('is written over a baseline, or over whatever is there with none, and answers the fingerprint written', () => {
    expectTypeOf<VaultFiles['writeText']>().toEqualTypeOf<
      (path: string, text: string, baseline: string | null) => Promise<Result<string, FileFailure>>
    >()
  })
})

describe('the prose of a note', () => {
  it('is written by writeBody, and the notes have no write of their own', () => {
    expectTypeOf<VaultNotes['writeBody']>().toEqualTypeOf<
      (path: string, body: string, observed: { body: string; at: string }) => Promise<string>
    >()
    expectTypeOf<keyof VaultNotes>().not.toEqualTypeOf<'write' | keyof VaultNotes>()
  })
})
