/**
 * The reports of one target's shards read as one: what each mutant was, its
 * outcome, and an id that survives edits elsewhere in its file.
 */
import { createHash } from 'node:crypto'
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { isAbsolute, join, normalize, relative } from 'node:path'
import { OUTPUT, root } from './targets.mjs'

/** The timeout share at which comparison requires checking individual mutants (#5138). */
const TIMEOUT_LIMIT_PERCENT = 5

/** The repository path of a report's file. */
export const getPath = (target, key, mutant) => {
  if (isAbsolute(key)) return relative(root, key)
  // gomutants keys a file by its name alone; its module-relative path opens the mutant id, up to the first colon.
  if (target.kind === 'go')
    return join(target.at, mutant.id.includes(':') ? mutant.id.split(':')[0] : key)
  return normalize(key)
}

/** The source a mutant replaced, on one line. */
export const getOriginalText = (source, { start, end }) => {
  if (!source) return ''
  const lines = source.split('\n')
  const text = lines
    .slice(start.line - 1, end.line)
    .map((line, at, all) => {
      const from = at === 0 ? start.column - 1 : 0
      const to = at === all.length - 1 ? end.column - 1 : line.length
      return line.slice(from, to)
    })
    .join(' ')
  return text.replace(/\s+/g, ' ').trim()
}

/**
 * Every mutant of the given reports, with `key`: the file, the mutator, the
 * replaced text, the replacement and how many identical ones precede it in the
 * file. The line is not part of it.
 */
export const readMutants = (target, reports) => {
  const mutants = []
  for (const report of reports) {
    for (const [key, file] of Object.entries(report.files ?? {})) {
      const ordered = [...file.mutants].sort(
        (a, b) =>
          a.location.start.line - b.location.start.line ||
          a.location.start.column - b.location.start.column,
      )
      const seen = new Map()
      for (const mutant of ordered) {
        const path = getPath(target, key, mutant)
        const original = getOriginalText(file.source, mutant.location)
        const replacement = (mutant.replacement ?? '').replace(/\s+/g, ' ').trim()
        const tuple = [path, mutant.mutatorName, original, replacement].join('\0')
        const occurrence = seen.get(tuple) ?? 0
        seen.set(tuple, occurrence + 1)
        mutants.push({
          key: createHash('sha1').update(`${tuple}\0${occurrence}`).digest('hex').slice(0, 10),
          path,
          line: mutant.location.start.line,
          mutator: mutant.mutatorName,
          original,
          replacement,
          status: mutant.status,
        })
      }
    }
  }
  return mutants
}

/** The lower bound counts only kills among covered mutants, including unresolved timeouts. */
export const getScore = (counts) => {
  const detected = counts.Killed ?? 0
  const undetected = counts.Survived ?? 0
  const timeouts = counts.Timeout ?? 0
  const total = detected + undetected + timeouts
  const lowerBound = total === 0 ? null : (100 * detected) / total
  const efficacy = 100 * timeouts >= TIMEOUT_LIMIT_PERCENT * total ? null : lowerBound
  return { detected, undetected, total, lowerBound, efficacy }
}

/** Counts by outcome and the efficacy of the target. */
export const summarize = (mutants) => {
  const counts = {}
  for (const { status } of mutants) counts[status] = (counts[status] ?? 0) + 1
  const { efficacy, lowerBound } = getScore(counts)
  return { counts, total: mutants.length, efficacy, lowerBound }
}

/** A timeout leaves the measured share of kills as a lower bound. */
export const formatEfficacy = ({ counts, efficacy, lowerBound }) => {
  if (!counts.Timeout) return efficacy === null ? 'n/a' : `${efficacy.toFixed(1)}%`
  const bound = `${Math.floor(lowerBound * 10) / 10}%`
  return efficacy === null ? `not measured (at least ${bound} killed)` : `at least ${bound}`
}

/** The mutants no test detects. */
export const getSurvivors = (mutants) => mutants.filter((one) => one.status === 'Survived')

/** The report files of every shard of a target. */
export const listReports = (target, dir = join(root, OUTPUT, 'reports')) => {
  if (!existsSync(dir)) return []
  const name = new RegExp(`^${target.name}(-\\d+-of-\\d+)?\\.json$`)
  return readdirSync(dir, { recursive: true })
    .filter((file) => name.test(file.split('/').pop()))
    .map((file) => JSON.parse(readFileSync(join(dir, file), 'utf8')))
}
