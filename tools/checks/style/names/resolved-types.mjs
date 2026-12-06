import fs from 'node:fs'
import path from 'node:path'
import ts from 'typescript'

// The parts of the function-names rule that the text of one line cannot decide: whether a member holds a function,
// and which method names a library interface fixes. Both read the types the TypeScript compiler resolves.

const programs = new Map()

/** The compiler options of the nearest tsconfig.json above the file, so aliases and workspace packages resolve. */
function readCompilerOptions(filePath) {
  const configPath = ts.findConfigFile(path.dirname(filePath), ts.sys.fileExists)
  const base = { noEmit: true, skipLibCheck: true, allowJs: false, module: ts.ModuleKind.ESNext, moduleResolution: ts.ModuleResolutionKind.Bundler }
  if (!configPath) return base
  const read = ts.readConfigFile(configPath, ts.sys.readFile)
  if (read.error) return base
  return { ...base, ...ts.parseJsonConfigFileContent(read.config, ts.sys, path.dirname(configPath)).options, noEmit: true }
}

function getProgram(filePath) {
  if (!programs.has(filePath)) programs.set(filePath, ts.createProgram([filePath], readCompilerOptions(filePath)))
  return programs.get(filePath)
}

function isCallable(checker, type) {
  if (type.flags & ts.TypeFlags.Any) return true
  const types = type.isUnion() ? type.types : [type]
  return types.some((one) => one.getCallSignatures().length > 0 || (one.flags & ts.TypeFlags.Any) !== 0)
}

/**
 * Whether the member named memberName on the line holds a function, by the type the compiler resolves for it.
 * A type that does not resolve may be a function, so it counts as one.
 */
export function isFunctionMember(filePath, memberName, lineNumber) {
  try {
    const program = getProgram(filePath)
    const source = program.getSourceFile(filePath)
    if (!source) return true
    const checker = program.getTypeChecker()
    let found = true
    const visit = (node) => {
      if ((ts.isPropertySignature(node) || ts.isPropertyDeclaration(node)) && node.name.getText(source) === memberName) {
        const line = source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1
        if (line === lineNumber) found = isCallable(checker, checker.getTypeAtLocation(node.name))
      }
      ts.forEachChild(node, visit)
    }
    visit(source)
    return found
  } catch {
    return true
  }
}

function readImportedFrom(source, name) {
  for (const statement of source.statements) {
    if (!ts.isImportDeclaration(statement) || !ts.isStringLiteral(statement.moduleSpecifier)) continue
    const bindings = statement.importClause?.namedBindings
    if (bindings && ts.isNamedImports(bindings) && bindings.elements.some((one) => one.name.text === name)) {
      return statement.moduleSpecifier.text
    }
  }
  return ''
}

function readInterfaceMembers(declarationFile, name) {
  const source = ts.createSourceFile(declarationFile, fs.readFileSync(declarationFile, 'utf8'), ts.ScriptTarget.Latest, true)
  const names = new Set()
  for (const statement of source.statements) {
    if (ts.isInterfaceDeclaration(statement) && statement.name.text === name) {
      for (const member of statement.members) if (member.name) names.add(member.name.getText(source))
    }
  }
  return names
}

function readLibraryContractNames(filePath, source, classDeclaration) {
  const names = new Set()
  const implemented = (classDeclaration.heritageClauses ?? [])
    .filter((clause) => clause.token === ts.SyntaxKind.ImplementsKeyword)
    .flatMap((clause) => clause.types)
  for (const type of implemented) {
    if (!ts.isIdentifier(type.expression)) continue
    const name = type.expression.text
    const specifier = readImportedFrom(source, name)
    if (!specifier || specifier.startsWith('.')) continue
    const resolved = ts.resolveModuleName(specifier, filePath, readCompilerOptions(filePath), ts.sys).resolvedModule
    if (!resolved) continue
    const real = fs.realpathSync(resolved.resolvedFileName)
    if (!real.includes(`${path.sep}node_modules${path.sep}`)) continue
    for (const member of readInterfaceMembers(real, name)) names.add(member)
  }
  return names
}

function isInstanceMember(member) {
  const modifiers = ts.canHaveModifiers(member) ? (ts.getModifiers(member) ?? []) : []
  return !modifiers.some((one) => [ts.SyntaxKind.PrivateKeyword, ts.SyntaxKind.ProtectedKeyword, ts.SyntaxKind.StaticKeyword].includes(one.kind))
}

/**
 * The lines of the public instance members of a class that a library interface fixes the name of: the members that the
 * interfaces named after `implements` declare, when the file imports them from a package under node_modules. An
 * interface declared in the repository can be renamed, so it fixes nothing.
 */
export function getContractMemberLines(filePath) {
  const lines = new Set()
  try {
    const source = ts.createSourceFile(filePath, fs.readFileSync(filePath, 'utf8'), ts.ScriptTarget.Latest, true)
    const visit = (node) => {
      if (ts.isClassDeclaration(node) && node.heritageClauses) {
        const names = readLibraryContractNames(filePath, source, node)
        for (const member of node.members) {
          if (member.name && (ts.isMethodDeclaration(member) || ts.isPropertyDeclaration(member)) && isInstanceMember(member) && names.has(member.name.getText(source))) {
            lines.add(source.getLineAndCharacterOfPosition(member.name.getStart(source)).line + 1)
          }
        }
      }
      ts.forEachChild(node, visit)
    }
    visit(source)
  } catch {
    // An interface that cannot be read fixes no name, so its methods are checked.
  }
  return lines
}
