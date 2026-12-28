/**
 * The last text the vault answered for one file, and the card ids it gave the cards sent without one.
 *
 * A file whose text is still the one last sent or read answers that text and not a new parse of the
 * file, which has no spaces at the end of a value and draws every part again under a new identity.
 */
import type { Result } from '@numen/plugin-sdk'
import { isSameTextVersion } from '../../../api/fingerprint'
import type { CardFileFormat, FileFailure, FoundFile } from './cardFileFormat'

interface VaultTextOptions<Content> {
  readonly format: CardFileFormat<Content>
  readonly getScreenContent: () => Content
  readonly onFound: (content: Content, found: FoundFile<Content>) => void
}

export function createVaultText<Content>(options: VaultTextOptions<Content>) {
  const { format, getScreenContent, onFound } = options
  let known: { readonly content: Content; readonly at: string } | null = null
  let sent: Content | null = null
  let isAwaitingCardIds = false

  const findBase = (found: FoundFile<Content>): Content | null => {
    if (known !== null && isSameTextVersion(known.at, found.at)) return known.content
    return sent !== null && format.isWritten(found.content, sent) ? sent : null
  }

  const recordRead = (found: FoundFile<Content>): Content => {
    const base = findBase(found)
    const content =
      base === null
        ? format.applyScreenIds(getScreenContent(), found.content)
        : format.applyAdditions(base, found.content)
    known = { content, at: found.at }
    onFound(content, found)
    return content
  }

  const readCardIds = async (path: string): Promise<void> => {
    if (!isAwaitingCardIds) return
    // The cards go without their ids until the next write or change of the file reads them again.
    const answer = await format.file.read(path).catch(() => null)
    if (!answer?.ok) return
    isAwaitingCardIds = false
    if (findBase(answer.value) !== null) recordRead(answer.value)
  }

  const fillCardIds = (content: Content): Content =>
    known === null || !format.cardIds ? content : format.cardIds.fill(content, known.content)

  const write = async (
    path: string,
    content: Content,
    baseline: string | null,
  ): Promise<Result<{ readonly at: string }, FileFailure>> => {
    await readCardIds(path)
    const next = fillCardIds(content)
    sent = next
    const answer = await format.file.write(path, next, baseline)
    sent = null
    if (!answer.ok) return answer
    known = { content: next, at: answer.value.at }
    isAwaitingCardIds = format.cardIds?.isMissing(next) ?? false
    await readCardIds(path)
    return answer
  }

  return { recordRead, fillCardIds, write }
}
