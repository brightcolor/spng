import type { ComponentChildren } from 'preact'
import { Icon } from '../components/Icon'
import { cn } from './Button'

/** A line that opens and closes what lies below it: an arrow that turns, the title and an optional note on the
 * right. `framed` draws a border around it; without it the line sits inside another surface or in text. */
export function Disclosure({ title, note, open, framed, children, class: cls, onToggle, id }: {
  title: ComponentChildren
  note?: ComponentChildren
  open?: boolean
  framed?: boolean
  children: ComponentChildren
  class?: string
  onToggle?: (open: boolean) => void
  id?: string
}) {
  return (
    <details id={id} class={cn('group/disclosure', framed && 'overflow-hidden rounded-xl border bg-card shadow-xs', cls)} open={open} onToggle={(e) => onToggle?.(e.currentTarget.open)}>
      <summary class={cn('flex min-h-(--control-touch) cursor-pointer list-none items-center gap-2 text-[13px] font-medium [&::-webkit-details-marker]:hidden', framed ? 'px-5 py-3' : 'py-1 text-muted-foreground hover:text-foreground')}>
        <Icon name="right" class="size-3.5 shrink-0 transition-transform group-open/disclosure:rotate-90 motion-reduce:transition-none" />
        <span class="min-w-0 flex-1">{title}</span>
        {note}
      </summary>
      {children}
    </details>
  )
}
