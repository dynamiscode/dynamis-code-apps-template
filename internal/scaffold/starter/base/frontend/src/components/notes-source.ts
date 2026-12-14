import { unified } from 'unified'
import remarkParse from 'remark-parse'
import remarkGfm from 'remark-gfm'

type MarkdownNode = { type: string; children?: MarkdownNode[]; url?: string; value?: string }

const parser = unified().use(remarkParse).use(remarkGfm)
const parse = (markdown: string) => parser.parse(markdown) as MarkdownNode
const unsafeNodes: Record<string, true> = { image: true, imageReference: true, definition: true, footnoteDefinition: true, footnoteReference: true }

export function canAttemptVisual(markdown: string): boolean {
  const visit = (node: MarkdownNode): boolean =>
    // Bare <u>/</u> is the one html the underline helper emits; any other
    // html (attributes, script, ...) stays source-only.
    (node.type !== 'html' || /^<\/?u\s*>$/i.test(node.value ?? '')) &&
    !unsafeNodes[node.type] &&
    (node.type !== 'link' || !node.url || /^(https?:|mailto:|\/|#)/i.test(node.url)) &&
    (node.children?.every(visit) ?? true)
  return visit(parse(markdown))
}

export const MAX_NOTES_LENGTH = 5000

export type NotesEdit = { value: string; start: number; end: number }

const withinLimit = (edit: NotesEdit): NotesEdit | null => edit.value.length <= MAX_NOTES_LENGTH ? edit : null

// Inline wrap/unwrap. Returns null (reject, never truncate) when the result would exceed MAX_NOTES_LENGTH.
export function wrapNotesSelection(value: string, start: number, end: number, left: string, right: string): NotesEdit | null {
  const selected = value.slice(start, end)
  // Already wrapped outside the selection: unwrap, keep the inner selection.
  if (start >= left.length && end > start && value.slice(start - left.length, start) === left && value.slice(end, end + right.length) === right) {
    return withinLimit({ value: value.slice(0, start - left.length) + selected + value.slice(end + right.length), start: start - left.length, end: end - left.length })
  }
  // Selection itself already wrapped: unwrap in place.
  if (selected.length > left.length + right.length && selected.startsWith(left) && selected.endsWith(right)) {
    const inner = selected.slice(left.length, selected.length - right.length)
    return withinLimit({ value: value.slice(0, start) + inner + value.slice(end), start, end: start + inner.length })
  }
  if (!selected) return withinLimit({ value: value.slice(0, start) + left + right + value.slice(start), start: start + left.length, end: start + left.length })
  return withinLimit({ value: value.slice(0, start) + left + selected + right + value.slice(end), start: start + left.length, end: end + left.length })
}

// One existing block prefix (heading/list/task/numbered/quote), indent preserved separately.
const BLOCK_PREFIX = /^(\s*)(?:#{1,6} |[-*+] \[[ xX]\] |[-*+] |\d+[.)] |> ?)?/

// Block prefix/toggle. Checklist detection includes checked `- [x]` lines, so
// toggling a fully-checked block strips the prefix instead of resetting it
// to unchecked. Mixed blocks (some carrying the prefix, some not) get the
// prefix on every non-empty line (numbered renumbered from 1); blank lines
// are preserved. Returns null when the result would exceed MAX_NOTES_LENGTH.
export function prefixNotesLines(value: string, start: number, end: number, kind: 'bullet' | 'numbered' | 'check'): NotesEdit | null {
  const lineStart = start === 0 ? 0 : value.lastIndexOf('\n', start - 1) + 1
  const lineEndIdx = value.indexOf('\n', end)
  const lineEnd = lineEndIdx === -1 ? value.length : lineEndIdx
  const lines = value.slice(lineStart, lineEnd).split('\n')
  const carries = (line: string) => kind === 'bullet' ? /^\s*[-*+] (?!\[)/.test(line) : kind === 'numbered' ? /^\s*\d+[.)] /.test(line) : /^\s*[-*+] \[[ xX]\] /.test(line)
  const touched = lines.filter((line) => line.trim() !== '')
  const toggleOff = touched.length > 0 && touched.every(carries)
  let n = 0
  const nextLines = lines.map((line) => {
    if (line.trim() === '') return line
    const match = BLOCK_PREFIX.exec(line)
    const indent = match?.[1] ?? ''
    const rest = line.slice(match?.[0].length ?? 0)
    if (toggleOff) return indent + rest
    n += 1
    const prefix = kind === 'bullet' ? '- ' : kind === 'numbered' ? `${n}. ` : '- [ ] '
    return indent + prefix + rest
  })
  const block = nextLines.join('\n')
  return withinLimit({ value: value.slice(0, lineStart) + block + value.slice(lineEnd), start: lineStart, end: lineStart + block.length })
}

export function sameMarkdownStructure(left: string, right: string): boolean {
  const structure = (markdown: string) => JSON.stringify(parse(markdown), (key, value) => key === 'position' ? undefined : value)
  return structure(left) === structure(right)
}
