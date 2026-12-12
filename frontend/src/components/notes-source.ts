import { unified } from 'unified'
import remarkParse from 'remark-parse'
import remarkGfm from 'remark-gfm'

type MarkdownNode = { type: string; children?: MarkdownNode[]; url?: string }

const parser = unified().use(remarkParse).use(remarkGfm)
const parse = (markdown: string) => parser.parse(markdown) as MarkdownNode
const unsafeNodes: Record<string, true> = { html: true, image: true, imageReference: true, definition: true, footnoteDefinition: true, footnoteReference: true }

export function canAttemptVisual(markdown: string): boolean {
  const visit = (node: MarkdownNode): boolean =>
    !unsafeNodes[node.type] &&
    (node.type !== 'link' || !node.url || /^(https?:|mailto:|\/|#)/i.test(node.url)) &&
    (node.children?.every(visit) ?? true)
  return visit(parse(markdown))
}

export function sameMarkdownStructure(left: string, right: string): boolean {
  const structure = (markdown: string) => JSON.stringify(parse(markdown), (key, value) => key === 'position' ? undefined : value)
  return structure(left) === structure(right)
}
