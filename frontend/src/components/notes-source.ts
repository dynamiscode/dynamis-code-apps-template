export function requiresPlainSource(markdown: string): boolean {
  return markdown !== '' && !/^[\p{L}\p{N}]+(?: [\p{L}\p{N}]+)*$/u.test(markdown)
}
