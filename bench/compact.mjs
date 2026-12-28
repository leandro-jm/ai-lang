// Read tokens from the syntax tree, including regular expressions and types.
import { readFileSync } from 'node:fs'
import ts from '../typescript/node_modules/typescript/lib/typescript.js'

function parse(source) {
  const root = ts.createSourceFile('app.ts', source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS)
  if (root.parseDiagnostics.length) throw new Error(root.parseDiagnostics[0].messageText)
  const tokens = []
  function visit(node) {
    const children = node.getChildren(root)
    if (children.length) return [node.kind, ...children.map(visit)]
    const text = node.getText(root)
    if (text) tokens.push(text)
    return [node.kind, text]
  }
  return { tree: JSON.stringify(visit(root)), tokens }
}

const original = parse(readFileSync(0, 'utf8'))
let compact = ''
for (const token of original.tokens) {
  if (/[\w$]$/.test(compact) && /^[\w$]/.test(token)) compact += ' '
  compact += token
}
compact += '\n'
if (parse(compact).tree !== original.tree) throw new Error('The TypeScript syntax tree changed')
process.stdout.write(compact)
