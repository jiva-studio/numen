const PROSE_PLACES = 'on|in|at|under|behind|beside|over|between|inside|above|below|before|after|by'
const PROSE_RULES = [
  {
    name: 'wear/dress',
    re: /\b(?:wear|wears|wearing|worn|dress|dresses|dressed|dressing|costume)\b/i,
    use: 'apply, use, show, style',
  },
  { name: 'hand over/back', re: /\b(?:hands?|handed) (?:back|over)\b/i, use: 'pass, return, give' },
  { name: 'speak', re: /\bspeaks\b/i, use: 'uses, supports, implements' },
  // "swallowed" is not listed: a swallowed error is the standard term for an error dropped without handling.
  { name: 'breathe/eat', re: /\b(?:breathes|breath|eats)\b/i, use: 'pause, remove' },
  { name: 'lit up', re: /\b(?:lit up|lights up)\b/i, use: 'highlighted' },
  {
    name: 'bring level',
    re: /\b(?:brings?|bringing|brought) (?:\w+ ){0,3}level\b/i,
    use: 'update',
  },
  {
    name: 'stands/sits at a place',
    re: new RegExp(`\\b(?:stands|sits) (?:${PROSE_PLACES})\\b`, 'i'),
    use: 'is in, is at, is under',
  },
  { name: 'nowhere to put', re: /\bnowhere to put\b/i, use: 'no trash, no location' },
]

// Figures that were found and removed from the Markdown documents. Code comments and strings are not checked against them.
const DOC_PROSE_RULES = [
  {
    name: 'idiom: personified or theatrical phrase',
    re: /\b(?:measures patience|never catches up|lost in the noise|says so plainly|the whole case for|what settles it|argues for|hangs? (?:off|under)|hanging under|of its own accord|brought into line|brings? into line|dragged in|mendable|keeps itself alive|behind (?:a|the) person's back|a guest in|hairball|safety catch|appetites?|takes you to|works seamlessly|navigate smoothly|smooth zooming|pick up where it left off|checks quietly|knows (?:none|nothing) (?:of|about)|calls? (?:it|the \w+) off|put right|putting [\w ]{1,20} right)\b/i,
    use: 'state the operation: depends on, is placed under, automatically, cancels, fixes',
  },
  {
    name: 'ground/door/hole as a figure',
    re: /\b(?:the ground (?:under|beneath)|the door marked|no door at all|shutting the door|three doors|the hole was)\b/i,
    use: 'background, port, gap',
  },
]

// 24. Narrative phrases in test titles, Go test names, t.Run names and comments. They fail in every mode;
// --staged and --changed-since count only the ones on added lines.
// A pointer, caret or focus that leaves an element is the DOM term (pointerleave, focusout), so it is not a departure.
const DEPARTURE_SUBJECT = String.raw`(?!(?:the|a|an|its) (?:pointer|mouse|cursor|caret|focus)\b)(?:it|they|(?:the|a|an|its|this|that|each|every) [\w-]+(?: [\w-]+)?)`
export const PHRASE_RULES = [
  {
    name: 'let go',
    re: /\b(?:lets?|letting) (?:(?:it|them) )?go\b(?! (?:code|programs?|packages?|modules?|files?|types?|binar\w*|tests?)\b)/i,
    use: '`releases pointer capture when the scope is disposed`, `clears the interval on dispose`',
  },
  {
    name: 'goes/leaves',
    re: new RegExp(
      String.raw`\b(?:when|before|after|once|until|while) ${DEPARTURE_SUBJECT} (?:goes(?: away)?|leaves|has gone|have gone|is gone|are gone)(?=\s*(?:$|[.,;:)'"` +
        '`' +
        String.raw`]|\b(?:and|or|but|so|then|when|before|after|while|until|once|first|again)\b))`,
      'i',
    ),
    use: '`when the scope is disposed`, `after the element is removed`',
  },
  {
    name: 'is told',
    re: /\b(?:is|are|was|were|be|been|being|gets?|got) told\b|\btold (?:to|of|about|apart)\b/i,
    use: '`is notified`, `receives the width`, `is configured to`, `distinguishes`',
  },
  {
    name: 'hears',
    re: /\b(?:hears|hear (?:of|about|back|from)|heard (?:of|about|back|from)|hearing (?:of|about|from)|to hear)\b/i,
    use: '`receives`, `is notified of`, `subscribes to`',
  },
  { name: 'comes back', re: /\b(?:comes?|came|coming) back\b/i, use: '`returns`, `is returned`' },
  {
    name: 'brings along',
    re: /\b(?:brings?|brought|bringing|takes?|took|carries|carry|carried) along\b/i,
    use: '`includes`, `passes`',
  },
  {
    name: 'nobody',
    re: /\bnobody\b/i,
    use: '`cancels the drag when no listener is registered`',
  },
  {
    name: 'put on',
    re: /,\s*(?:put|laid) (?:on|onto|in|into) (?:the|a|an)\b|\bput on the (?:screen|page|window|line|clipboard|wire)\b/i,
    use: '`Converts a viewport point to screen coordinates.`, `copies the path to the clipboard`',
  },
  {
    name: 'answers whether',
    re: /\b(?:answers|tells|says) (?:whether|if)\b/i,
    use: '`Returns whether`, `Reports whether`',
  },
  {
    name: 'stays where',
    re: /\bstay(?:s|ed)? where (?:it|they) (?:is|are|was|were)\b|\bwhere (?:it|they) (?:sits?|lands?|stands?)\b|\blands? nowhere\b|\ball there is\b/i,
    use: '`keeps its position when the list has one item`, `has no drop target`',
  },
  {
    name: 'what it holds',
    re: /\bwhat (?:it|they) (?:holds?|carry|carries|keeps?)\b/i,
    use: '`its contents`, `its value`',
  },
  {
    name: 'does not take',
    re: /\b(?:did|does|do) not take\b(?! (?:effect|place|long|into account|arguments?|parameters?|a context|ctx|ownership)\b)/i,
    use: '`reports an error when the core rejects the tab report`, `does not accept`',
  },
]

const RE_INLINE_CODE = /`[^`]*`/g

/** The phrase rule a test title or comment breaks, or null. Backtick-quoted words are not checked. */
export function findPhraseRule(text) {
  const plain = text.replace(RE_INLINE_CODE, ' ')
  return PHRASE_RULES.find((rule) => rule.re.test(plain)) ?? null
}

/** The prose rule a text breaks, or null. Backtick-quoted words are not checked. */
export function findDocProseRule(text) {
  const plain = text.replace(RE_INLINE_CODE, ' ')
  return DOC_PROSE_RULES.find((rule) => rule.re.test(plain)) ?? findProseRule(text)
}

export function findProseRule(text) {
  const plain = text.replace(RE_INLINE_CODE, ' ')
  return PROSE_RULES.find((rule) => rule.re.test(plain)) ?? null
}

const UI_WORDS_RULES = [
  { name: 'relative clause', re: /\b(?:that|which|who|whose)\b/i },
  {
    name: 'narrative opener',
    re: /^(?:(?:Nothing|Nobody|Something|Whatever)\b|(?:That|These|Those)(?:['’](?:s|re|ll|d|ve)|\s+(?:is|are|was|were|did|does|do|has|have|had|will|won|would|can|could|cannot|should|may|might|must)(?:n['’]t)?)\b)/,
  },
  { name: 'consequence clause', re: /,\s*so\b/i },
  {
    name: 'self narration',
    re: /\b(?:the window|a person|the person|numen did|did not say why)\b/i,
  },
]

/** The words-file rule a UI string breaks, or null. */
export function findUiWordsRule(text) {
  const plain = text.replace(/\$\{[^}]*\}/g, 'X').trim()
  const prose = findProseRule(plain)
  if (prose) return { name: prose.name }
  if (!/\s/.test(plain)) return null
  return UI_WORDS_RULES.find((rule) => rule.re.test(plain)) ?? null
}

// 22. Advisory prose rules. Counted as findings only with --strict; reported as counts otherwise.
export const ADVISORY_COMMENT_RULES = [
  {
    name: 'rationale',
    re: /\b(?:rather than|instead of|otherwise|would have|so that|to avoid|which is why|no longer|used to|previously|formerly|now (?:reads|returns|uses|takes))\b/i,
  },
  {
    name: 'actor',
    re: /\b(?:the person|a person|the person's|nobody|no one|whoever|somebody|someone)\b/i,
  },
  {
    name: 'narrative-verb',
    re: /\b(?:stands|stood|sits|sat|hands (?:back|over|it)|tells|told|says|said|asks|asked|owes|owed|refuses|wears|worn|travels|reaches|listens|hears|knows|wants|walks (?:the|a)|lies)\b/i,
  },
  {
    name: 'poetic-noun',
    re: /\b(?:the picture|ink|shadow|breath|in the air|front door|back door|room|hand|ground)\b/i,
  },
  {
    name: 'filler',
    re: /\b(?:just|actually|really|very|simply|quite|kind of|a little|basically|in fact)\b/i,
  },
]
