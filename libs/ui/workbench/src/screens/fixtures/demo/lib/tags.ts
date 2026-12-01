/** The tags of the notes the demo draws, by path, and the color token each tag is drawn in. */
export const TAGS: Readonly<Record<string, readonly string[]>> = {
  'physics/Entropy.md': ['Thermodynamics'],
  'physics/The second law.md': ['Thermodynamics'],
  "computation/Landauer's principle.md": ['Information'],
  'reading/Boltzmann 1877.pdf': ['Source'],
  'Reading list.md': ['Draft'],
}

const COLORS: Readonly<Record<string, number>> = {
  Thermodynamics: 1,
  Information: 2,
  Core: 3,
  Exam: 4,
  Draft: 5,
  Paradox: 6,
  Source: 7,
}

export const getTagColor = (tag: string): string => `var(--numen-tag-${COLORS[tag] ?? 8})`
export const getTags = (path: string): readonly string[] => TAGS[path] ?? []
