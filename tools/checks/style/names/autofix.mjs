/**
 * Removes each `//` comment whose text from its first `//` matches one of the patterns, with
 * the spaces and tabs before it and the line break after it.
 */
function removeMatchingLineComments(text, patterns) {
  const lines = text.split('\n')
  let result = ''
  for (const [index, line] of lines.entries()) {
    const start = line.indexOf('//')
    if (start !== -1 && patterns.some((re) => re.test(line.slice(start)))) {
      let end = start
      while (end > 0 && (line[end - 1] === ' ' || line[end - 1] === '\t')) end--
      result += line.slice(0, end)
    } else {
      result += index === lines.length - 1 ? line : `${line}\n`
    }
  }
  return result
}

export function applyAutoFixes(content) {
  let modified = content
  modified = modified.replace(/\bnew\s+Promise(?:\s*<[^>]+>)?\s*\(\s*\(\s*wake\s*[,)]/g, (m) =>
    m.replace(/\bwake\b/, 'resolve'),
  )
  modified = modified.replace(/\bconst\s+nap\s*=\s*\(\)\s*=>/g, 'const delay = () =>')
  modified = modified.replace(
    /\btype\s+TallyUnit\s*=\s*'things'\s*\|/g,
    "type TallyUnit = 'items' |",
  )
  modified = modified.replace(/\bunit:\s*'things'/g, "unit: 'items'")

  // Clean known poetic docblocks
  modified = modified.replace(
    /\/\*\*\s*\*\s*What a fenced block can be written in\.[\s\S]*?\*\//g,
    '/** Supported code block syntax highlighting languages for CodeMirror markdown. */',
  )
  modified = modified.replace(
    /\/\*\*\s*One run of the book's text as it is drawn\.\s*\*\//g,
    '/** Single contiguous text run in rendered book. */',
  )
  modified = modified.replace(
    /\/\*\*\s*Where the run begins, in bytes of the book's text\.\s*\*\//g,
    '/** Byte offset where the text run begins. */',
  )
  modified = modified.replace(
    /\/\*\*\s*The element the run is drawn in\.\s*\*\//g,
    '/** DOM element containing the rendered text run. */',
  )
  modified = modified.replace(
    /\/\*\*\s*Which way a swipe turns the page: the page follows the hand\.\s*\*\//g,
    '/** Determine page turn direction from swipe delta. */',
  )
  modified = modified.replace(
    /\/\*\*\s*How far a hand travels sideways before it is a swipe, in CSS pixels\.\s*\*\//g,
    '/** Minimum horizontal distance in CSS pixels for a swipe gesture. */',
  )
  modified = modified.replace(
    /\/\*\*\s*How much of either edge of the reading area is a press that turns, as a share of it\.\s*\*\//g,
    '/** Edge margin ratio of the reading area that triggers a page turn tap. */',
  )
  modified = modified.replace(
    /\/\*\*\s*\*\s*The address a position in the text stands in[\s\S]*?\*\//g,
    '/** Resolves destination addresses for links and wikilinks in editor text. */',
  )
  modified = modified.replace(
    /\/\*\*\s*A drawn link is followed with the platform's modifier held down\.\s*\*\//g,
    '/** Handles ctrl/cmd click on links to open their destination addresses. */',
  )
  modified = modified.replace(
    /\bconst\s+at\s*=\s*view\.posAtCoords/g,
    'const pos = view.posAtCoords',
  )
  modified = modified.replace(
    /\bgetAddress\s*\(\s*view\.state\s*,\s*at\s*\)/g,
    'getLinkAddressAt(view.state, pos)',
  )

  // Remove useless poetic single-line comments
  const POETIC_PATTERNS = [
    /\/\/\s*A\s+mark\s+shown\s+under\s+the\s+caret\s+is\s+quieter/i,
    /is\s+quieter\s+than\s+the\s+words\s+it\s+marks/i,
    /which\s+is\s+why\s+this\s+exists/i,
    /owes\s+the\s+person\s+an\s+answer/i,
    /stylesheet\s+the\s+window\s+wears/i,
    /brackets\s+answer\s+one\s+question/i,
    /stencil\s+a\s+card\s+is\s+cut\s+by/i,
    /making\s+a\s+file\s+from\s+nothing/i,
    /stands\s+taller\s+than/i,
    /larger\s+than\s+the\s+room/i,
    /larger\s+than\s+the\s+material/i,
    /reached\s+further\s+than/i,
    /follows\s+the\s+hand/i,
  ]
  return removeMatchingLineComments(modified, POETIC_PATTERNS)
}
