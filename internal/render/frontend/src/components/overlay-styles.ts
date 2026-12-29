import { cn } from '../lib/utils'

export const overlayPanelClass =
  'absolute z-10 overflow-auto overscroll-contain rounded-lg border bg-card shadow-panel contrast-more:border-foreground'

export const segmentedControlClass = 'flex items-center gap-0.5'

export const segmentButtonClass =
  'h-7 rounded-sm px-2.5 text-xs max-[700px]:px-1.5'

export const menuPanelClass = cn(overlayPanelClass, 'relative z-[60] w-80 max-w-[min(24rem,calc(100vw-2rem))] px-1 py-1 text-foreground')

export const menuItemClass = 'flex min-h-7 min-w-0 cursor-pointer items-center gap-2 rounded-sm px-2 py-1 text-xs outline-none hover:bg-accent/70 focus-visible:bg-accent'
