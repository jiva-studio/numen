/** What a story file declares, read from its source with the TypeScript parser. */
import ts from 'typescript'

class NotLiteral extends Error {}

/** The expression inside type assertions and parentheses. */
export const unwrap = (node) => {
  let at = node
  while (
    at &&
    (ts.isAsExpression(at) || ts.isSatisfiesExpression(at) || ts.isParenthesizedExpression(at))
  ) {
    at = at.expression
  }
  return at
}

/** The value of an expression written in literals; throws on any other expression. */
export const readLiteral = (node) => {
  const at = unwrap(node)
  if (ts.isStringLiteral(at) || ts.isNoSubstitutionTemplateLiteral(at)) return at.text
  if (ts.isNumericLiteral(at)) return Number(at.text)
  if (at.kind === ts.SyntaxKind.TrueKeyword) return true
  if (at.kind === ts.SyntaxKind.FalseKeyword) return false
  if (ts.isArrayLiteralExpression(at)) return at.elements.map(readLiteral)
  if (ts.isObjectLiteralExpression(at)) {
    const value = {}
    for (const property of at.properties) {
      if (!ts.isPropertyAssignment(property)) throw new NotLiteral()
      const key = property.name
      if (!ts.isIdentifier(key) && !ts.isStringLiteral(key)) throw new NotLiteral()
      value[key.text] = readLiteral(property.initializer)
    }
    return value
  }
  throw new NotLiteral()
}

/** The value of the property `key` of an object literal, or undefined when it has none. */
export const getProperty = (object, key) =>
  object.properties.find(
    (property) =>
      ts.isPropertyAssignment(property) &&
      (ts.isIdentifier(property.name) || ts.isStringLiteral(property.name)) &&
      property.name.text === key,
  )?.initializer

/** The literal tags of a meta or a story object; none when it has no tags. */
export const getTags = (object) => {
  const tags = object && getProperty(object, 'tags')
  if (!tags) return []
  try {
    const value = readLiteral(tags)
    return Array.isArray(value) ? value : []
  } catch {
    return []
  }
}

/** The title, the meta object, the exported story objects and their names, of one story source. */
export const readStoryFile = (path, text) => {
  const source = ts.createSourceFile(path, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS)
  const objects = new Map()
  const exported = []
  let defaultName
  for (const statement of source.statements) {
    if (ts.isExportAssignment(statement)) {
      const value = unwrap(statement.expression)
      if (ts.isIdentifier(value)) defaultName = value.text
      else if (ts.isObjectLiteralExpression(value)) objects.set('default', value)
      continue
    }
    if (!ts.isVariableStatement(statement)) continue
    const isExported = statement.modifiers?.some((one) => one.kind === ts.SyntaxKind.ExportKeyword)
    for (const declaration of statement.declarationList.declarations) {
      if (!ts.isIdentifier(declaration.name)) continue
      const name = declaration.name.text
      const value = declaration.initializer && unwrap(declaration.initializer)
      if (value && ts.isObjectLiteralExpression(value)) objects.set(name, value)
      if (isExported && /^[A-Z]/.test(name)) exported.push(name)
    }
  }
  const meta = objects.get(defaultName ?? 'default')
  const titleNode = meta && getProperty(meta, 'title')
  let title
  try {
    title = titleNode ? readLiteral(titleNode) : undefined
  } catch {
    title = undefined
  }
  return {
    title,
    meta,
    stories: exported.map((name) => ({ name, object: objects.get(name) })),
  }
}
