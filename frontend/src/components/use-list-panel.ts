import { useLayoutEffect, useRef } from 'react'

// Measure the rendered width so zoom, translated labels and theme spacing stay in bounds.
export function useListPanel(open: boolean, align: 'left' | 'right' = 'left') {
  const root = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    if (!open) return
    function position() {
      const anchor = root.current
      const panel = anchor?.querySelector<HTMLElement>('.list-popover')
      if (!anchor || !panel) return
      if (getComputedStyle(panel).position === 'fixed') {
        for (const key of ['left', 'right', 'top', 'bottom', 'max-height']) panel.style.removeProperty(key)
        return
      }
      const rect = anchor.getBoundingClientRect()
      const width = panel.offsetWidth
      const preferred = align === 'right' ? rect.right - width : rect.left
      const left = Math.max(12, Math.min(preferred, document.documentElement.clientWidth - width - 12))
      const below = window.innerHeight - rect.bottom
      const above = rect.top > below
      // Leave an 8px trigger gap and 12px viewport gutter.
      const available = Math.max(0, Math.max(rect.top, below) - 20)
      Object.assign(panel.style, {
        left: `${left - rect.left}px`, right: 'auto',
        top: above ? 'auto' : 'calc(100% + 8px)',
        bottom: above ? 'calc(100% + 8px)' : 'auto',
        maxHeight: `min(75dvh, ${available}px)`,
      })
    }
    position()
    window.addEventListener('resize', position)
    window.addEventListener('scroll', position, true)
    return () => {
      window.removeEventListener('resize', position)
      window.removeEventListener('scroll', position, true)
    }
  }, [open, align])
  return root
}
