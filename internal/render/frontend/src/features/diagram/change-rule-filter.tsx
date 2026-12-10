import { Check, ChevronDown, CircleHelp, Filter, Flag, Minus, SlidersHorizontal, X } from 'lucide-react'
import { DropdownMenu } from 'radix-ui'
import { useLayoutEffect, useRef, useState } from 'react'
import { overlayPanelClass } from '../../components/overlay-styles'
import type { ChangeRule, ChangeRuleReport } from '../../lib/graph.types'
import { countLabel } from '../../lib/graph-view'
import { cn } from '../../lib/utils'
import { Button } from '../../ui/button'
import { buttonVariants } from '../../ui/button.variants'
import { checkboxStyles } from '../../ui/checkbox.variants'
import { Icon } from '../../ui/icon'

const itemClass = 'flex min-h-7 min-w-0 cursor-pointer items-center gap-2 rounded-sm px-2 py-1 text-xs outline-none hover:bg-accent/70 focus-visible:bg-accent'
const sectionLabel = 'px-2 py-1 text-[11px] font-semibold text-muted-foreground'

function RuleOption({ rule, count, duplicate }: { rule: ChangeRule; count: number; duplicate: boolean }) {
  const { id, message, unavailable } = rule
  const status = count ? Flag : unavailable ? CircleHelp : Minus
  return (
    <>
      <Icon icon={status} className={cn('size-3.5 shrink-0', count ? 'text-foreground' : 'text-muted-foreground')} />
      <span className="min-w-0 flex-1">
        <span className="block truncate font-medium" title={message}>{message}</span>
        {duplicate && <span className="block truncate text-[11px] text-muted-foreground" title={id}>{id}</span>}
        {!!unavailable && <span className="block text-[11px] text-muted-foreground">Could not evaluate · {unavailable}</span>}
      </span>
      <span className="shrink-0 text-muted-foreground">
        <span aria-hidden="true">{count}</span>
        <span className="sr-only">{countLabel(count, 'matching resource')}</span>
      </span>
    </>
  )
}

export function ChangeRuleFilter({ report, matches, applied, onApply, visibleCount }: {
  report: ChangeRuleReport
  matches: ReadonlyMap<string, number>
  applied: ReadonlySet<string>
  onApply: (rules: ReadonlySet<string>) => void
  visibleCount: number
}) {
  const [draft, setDraft] = useState<ReadonlySet<string>>()
  const trigger = useRef<HTMLButtonElement>(null)
  const firstCheckbox = useRef<HTMLDivElement>(null)
  const editing = draft !== undefined
  useLayoutEffect(() => {
    if (editing) firstCheckbox.current?.focus()
  }, [editing])

  const messages = new Map<string, number>()
  for (const { message } of report.rules) messages.set(message, (messages.get(message) ?? 0) + 1)
  const duplicate = (rule: ChangeRule) => (messages.get(rule.message) ?? 0) > 1
  const ruleLabel = (rule: ChangeRule) => duplicate(rule) ? `${rule.message} (${rule.id})` : rule.message
  const selected = report.rules.filter(({ id }) => applied.has(id))
  const selectionLabel = selected.length > 1 ? 'Custom selection' : selected[0] ? ruleLabel(selected[0]) : 'All changes'
  const unavailable = selected.reduce((sum, rule) => sum + (rule.unavailable ?? 0), 0)
  const remove = (id?: string) => {
    trigger.current?.focus()
    onApply(id === undefined ? new Set() : new Set([...applied].filter((rule) => rule !== id)))
  }

  return (
    <div className="grid max-h-60 shrink-0 grid-cols-1 gap-1 overflow-y-auto border-t px-2.5 py-2 [&>[data-slot=native-select-wrapper]]:w-full">
      {!!report.rules.length && (
        <>
          <div className="flex items-center gap-1.5">
            <Icon icon={Filter} className="size-3.5 shrink-0" />
            <span className="min-w-0 flex-1 font-semibold text-foreground">Rule filter</span>
            <span>{countLabel(report.rules.length, 'rule')}</span>
          </div>
          <DropdownMenu.Root modal={false} onOpenChange={(open) => { if (!open) setDraft(undefined) }}>
            <DropdownMenu.Trigger asChild>
              <Button ref={trigger} type="button" variant="outline" size="sm"
                className="w-full min-w-0 justify-between text-xs"
                aria-label={`Rule filter: ${selectionLabel}${selected.length > 1 ? `, ${countLabel(selected.length, 'rule')}` : ''}`}>
                <span className="min-w-0 flex-1 truncate text-left">{selectionLabel}</span>
                {selected.length > 1 && <span className="text-muted-foreground">{countLabel(selected.length, 'rule')}</span>}
                <Icon icon={ChevronDown} className="size-3.5" />
              </Button>
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <DropdownMenu.Content aria-label="Rule filter" align="start" sideOffset={4} collisionPadding={12} loop
                style={{ maxHeight: 'min(15rem, var(--radix-dropdown-menu-content-available-height, 15rem))' }}
                className={cn(overlayPanelClass, 'relative z-[60] w-80 max-w-[min(24rem,calc(100vw-2rem))] px-1 py-1 text-foreground')}>
                {draft === undefined ? (
                  <>
                    <DropdownMenu.RadioGroup value={selected.length === 0 ? '' : selected.length === 1 ? selected[0].id : undefined}
                      onValueChange={(id) => onApply(new Set(id ? [id] : []))}>
                      <DropdownMenu.RadioItem value="" className={itemClass}>
                        <span className="flex-1 font-medium">All changes</span>
                        <DropdownMenu.ItemIndicator><Icon icon={Check} className="size-3.5" /></DropdownMenu.ItemIndicator>
                      </DropdownMenu.RadioItem>
                      <DropdownMenu.Separator className="my-1 border-t" />
                      <DropdownMenu.Label className={sectionLabel}>Rules</DropdownMenu.Label>
                      {report.rules.map((rule) => (
                        <DropdownMenu.RadioItem key={rule.id} value={rule.id} textValue={ruleLabel(rule)} className={itemClass}>
                          <RuleOption rule={rule} count={matches.get(rule.id) ?? 0} duplicate={duplicate(rule)} />
                          <span className="size-3.5 shrink-0">
                            <DropdownMenu.ItemIndicator><Icon icon={Check} className="size-3.5" /></DropdownMenu.ItemIndicator>
                          </span>
                        </DropdownMenu.RadioItem>
                      ))}
                    </DropdownMenu.RadioGroup>
                    <DropdownMenu.Separator className="my-1 border-t" />
                    <DropdownMenu.Item className={itemClass} onSelect={(event) => {
                      event.preventDefault()
                      setDraft(applied)
                    }}>
                      <Icon icon={SlidersHorizontal} className="size-3.5 shrink-0" />
                      <span className="min-w-0 flex-1">
                        <span className="block font-medium">Custom selection</span>
                        <span className="block text-[11px] text-muted-foreground">Combine multiple rules</span>
                      </span>
                      {selected.length > 1 && <Icon icon={Check} className="size-3.5 shrink-0" />}
                    </DropdownMenu.Item>
                  </>
                ) : (
                  <>
                    <DropdownMenu.Label className={sectionLabel}>Custom selection</DropdownMenu.Label>
                    {report.rules.map((rule, index) => (
                      <DropdownMenu.CheckboxItem key={rule.id} ref={index === 0 ? firstCheckbox : undefined}
                        className={itemClass} textValue={ruleLabel(rule)} checked={draft.has(rule.id)}
                        onSelect={(event) => event.preventDefault()}
                        onCheckedChange={(checked) => setDraft((current) => {
                          const next = new Set(current)
                          if (checked) next.add(rule.id)
                          else next.delete(rule.id)
                          return next
                        })}>
                        <span className={checkboxStyles.root} data-state={draft.has(rule.id) ? 'checked' : 'unchecked'}>
                          <DropdownMenu.ItemIndicator className={checkboxStyles.indicator}>
                            <Icon icon={Check} className={checkboxStyles.icon} />
                          </DropdownMenu.ItemIndicator>
                        </span>
                        <RuleOption rule={rule} count={matches.get(rule.id) ?? 0} duplicate={duplicate(rule)} />
                      </DropdownMenu.CheckboxItem>
                    ))}
                    <div className="flex items-center gap-1.5 border-t px-2 py-1">
                      <span className="min-w-0 flex-1 text-muted-foreground">{countLabel(draft.size, 'rule')} selected</span>
                      <DropdownMenu.Item className={buttonVariants({ variant: 'ghost', size: 'xs' })}
                        onSelect={(event) => { event.preventDefault(); setDraft(new Set()) }}>Reset</DropdownMenu.Item>
                      <DropdownMenu.Item className={cn(buttonVariants({ size: 'xs' }), !draft.size && 'opacity-50')}
                        disabled={!draft.size} onSelect={() => onApply(draft)}>Apply selection</DropdownMenu.Item>
                    </div>
                  </>
                )}
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
          {!!selected.length && (
            <div className="flex max-h-28 flex-wrap items-center gap-1 overflow-y-auto">
              {selected.map((rule) => (
                <Button key={rule.id} type="button" size="xs" variant="outline" className="max-w-full min-w-0"
                  aria-label={`Remove rule filter: ${ruleLabel(rule)}`} title={ruleLabel(rule)} onClick={() => remove(rule.id)}>
                  <span className="min-w-0 truncate">{ruleLabel(rule)}</span>
                  <Icon icon={X} className="size-3 shrink-0" />
                </Button>
              ))}
              <Button type="button" size="xs" variant="ghost" onClick={() => remove()}>Clear</Button>
            </div>
          )}
          <p role="status">{selected.length ? `Showing ${countLabel(visibleCount, 'resource')}` : 'Showing all resources'}
            {!!unavailable && <span> · {countLabel(unavailable, 'result')} could not be evaluated</span>}
          </p>
        </>
      )}
      {!!report.evaluated?.length && <p className="break-words">Evaluated · {report.evaluated.join(', ')}</p>}
      {!!report.skipped?.length && <p className="break-words">Skipped · {report.skipped.join(', ')}</p>}
    </div>
  )
}
