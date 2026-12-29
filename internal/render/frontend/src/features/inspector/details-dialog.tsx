import { AnimatePresence } from 'motion/react'
import { ArrowLeft, Network, X } from 'lucide-react'
import { Dialog as RadixDialog } from 'radix-ui'
import { useRef, type ReactNode, type RefObject } from 'react'
import { Dock } from '../../components/dock'
import { MotionContent } from '../../components/motion-content'
import { ResizeHandle } from '../../components/resize-handle'
import { ServiceIcon } from '../../components/service-icon'
import { serviceFor } from '../../lib/graph-projection'
import { shortResourceType, topologyNames } from '../../lib/graph-view'
import type { ChangeRule, GraphEdge, ResourcesById, ServiceIcons, Topology } from '../../lib/graph.types'
import { Box } from '../../ui/box'
import { Button } from '../../ui/button'
import { Dialog } from '../../ui/dialog'
import { DialogClose } from '../../ui/dialog-close'
import { DialogTitle } from '../../ui/dialog-title'
import { Icon } from '../../ui/icon'
import { NativeSelect } from '../../ui/native-select'
import { NativeSelectOption } from '../../ui/native-select-option'
import { Text } from '../../ui/text'
import { EdgeDetails, inspectorServiceIconSrc, ResourceDetails } from './details'
import type { InspectorPage, OpenRelation, OpenResource, useInspector } from './use-inspector'

const styles = {
  dialog: 'report-inspector flex min-h-0 shrink-0 flex-col border-l bg-card outline-none',
  chrome: 'flex min-h-11 shrink-0 items-center gap-2 border-b px-2.5 [&_.service-icon]:size-5',
  label: 'block truncate text-[11px] leading-4 text-muted-foreground',
  body: 'relative min-h-0 flex-1 overflow-auto overscroll-contain px-2.5 pb-2 text-sm wrap-anywhere',
  title: 'truncate text-sm leading-4 font-semibold',
}

export const inspectorStyles = styles

export function InspectorHeader({ title, label, labelTitle, icon, back, closeButton }: {
  title?: string; label: string; labelTitle?: string; icon?: ReactNode
  back?: () => void; closeButton?: RefObject<HTMLButtonElement | null>
}) {
  return (
    <Box as="header" className={styles.chrome}>
      {back && (
        <Button id="inspector-back" variant="ghost" size="icon-xs" aria-label="Back to previous details"
          title="Back to previous details" onClick={back}>
          <Icon icon={ArrowLeft} />
        </Button>
      )}
      {icon}
      <Box className="min-w-0 flex-1">
        <DialogTitle className={styles.title} title={title}>{title}</DialogTitle>
        <Text id="inspector-label" className={styles.label} title={labelTitle}>
          {label}
        </Text>
      </Box>
      <DialogClose asChild>
        <Button id="clear-selection" ref={closeButton} variant="ghost" size="icon-xs" aria-label="Close details" title="Close details">
          <Icon icon={X} />
        </Button>
      </DialogClose>
    </Box>
  )
}

type ResourceWorkflowLinks = {
  forResource: (id: string) => readonly { id: string; label: string }[]
  onSelect: (id: string) => void
}

type DependentControls = {
  active?: {
    topology?: Topology
    terraform: boolean
    count: number
    setTopology?: (topology: Topology) => void
    links: GraphEdge[]
  }
  toggle: () => void
}

function DependentsControl({ active, toggle, buttonRef }: DependentControls & { buttonRef: RefObject<HTMLButtonElement | null> }) {
  const snapshots = active?.terraform ? { before: 'Plan prior state', after: 'Planned state' } : topologyNames

  return (
    <Box className="shrink-0 space-y-2 border-b px-2.5 py-2">
      <Box className="flex flex-wrap items-center justify-between gap-2">
        {active?.setTopology ? (
          <NativeSelect aria-label="Dependent resources snapshot" size="sm" value={active.topology}
            onChange={(event) => {
              const { value } = event.currentTarget
              if (value === 'before' || value === 'after') active.setTopology?.(value)
            }}>
            <NativeSelectOption value="before">{snapshots.before}</NativeSelectOption>
            <NativeSelectOption value="after">{snapshots.after}</NativeSelectOption>
          </NativeSelect>
        ) : active?.topology && <Text className={styles.label}>{snapshots[active.topology]}</Text>}
        <Button ref={buttonRef} type="button" size="sm" variant={active ? 'ghost' : 'outline'} aria-pressed={Boolean(active)} onClick={toggle}>
          <Icon icon={active ? X : Network} />
          {active ? 'Hide dependents' : 'Show dependents'}
        </Button>
      </Box>
      {active && (
        <>
          <Text as="p" role="status" className="text-xs text-muted-foreground">
            {active.count === 0 ? 'No downstream dependencies recorded in this snapshot'
              : `${active.count} dependent ${active.count === 1 ? 'resource' : 'resources'}`}
          </Text>
          {active.terraform && active.topology === 'before' && (
            <Text as="p" className="text-xs text-muted-foreground">
              Terraform can include dependencies from the new configuration in its plan’s prior state.
            </Text>
          )}
        </>
      )}
    </Box>
  )
}

function getPageTitle(page: InspectorPage | undefined, byId: ResourcesById) {
  if (!page) return
  if (page.item) return page.item.name
  if (page.edges.length !== 1) return `Connections (${page.edges.length})`
  const [{ from, to }] = page.edges
  return `${byId.get(from)!.name} → ${byId.get(to)!.name}`
}

function getPageLabel(page: InspectorPage | undefined) {
  if (!page?.item) return 'Connection inspector'
  return page.item.group ? 'Resource group' : 'Resource inspector'
}

export function DetailsDialog({
  inspector,
  byId,
  icons,
  onResource,
  onEdges,
  changeRules,
  dependents,
  resourceWorkflows,
  compact,
  suspended,
}: {
  inspector: ReturnType<typeof useInspector>
  byId: ResourcesById
  icons: ServiceIcons
  onResource: OpenResource
  onEdges: OpenRelation
  changeRules?: ReadonlyMap<string, ChangeRule>
  dependents?: DependentControls
  resourceWorkflows?: ResourceWorkflowLinks
  compact: boolean
  suspended: boolean
}) {
  const { pages, body, closeButton, back, close, restoreGraphFocus } = inspector
  const dependentsButton = useRef<HTMLButtonElement>(null)
  const focusDependentsButton = useRef(false)
  const page = pages.at(-1)
  const title = getPageTitle(page, byId)
  const node = page?.item?.node
  const label = getPageLabel(page)

  return (
    <AnimatePresence>
      {page && <Dock kind="inspector">
        {(present, resizable) => (
          <Dialog modal={compact && !suspended && !dependents?.active} open={present} onOpenChange={(open) => { if (!open) close() }}>
            <RadixDialog.Content
              forceMount
              id="inspector"
              aria-describedby={undefined}
              className={styles.dialog}
              data-show-dependents={dependents?.active ? '' : undefined}
              onOpenAutoFocus={(event) => {
                event.preventDefault()
                const target = focusDependentsButton.current ? dependentsButton.current : closeButton.current
                focusDependentsButton.current = false
                target?.focus({ preventScroll: true })
              }}
              onCloseAutoFocus={restoreGraphFocus}
              onEscapeKeyDown={(event) => {
                if (!present || suspended || (event.target instanceof Element && event.target.closest('#report-cost-window')))
                  event.preventDefault()
              }}
              onInteractOutside={(event) => { if (!present || !compact || dependents?.active) event.preventDefault() }}
            >
              {!compact && resizable && <ResizeHandle panelId="inspector" axis="width" label="Resize inspector" />}
              <InspectorHeader title={title} label={node ? shortResourceType(node) : label} labelTitle={node?.type}
                icon={node && <ServiceIcon icon={inspectorServiceIconSrc(serviceFor(node), icons)} />}
                back={pages.length > 1 ? back : undefined} closeButton={closeButton} />
              {dependents && (
                <DependentsControl {...dependents} buttonRef={dependentsButton} toggle={() => {
                  // Radix remounts the content when switching modality on compact screens.
                  focusDependentsButton.current = compact && !suspended
                  dependents.toggle()
                }} />
              )}
              <Box id="details" ref={body} className={styles.body}>
                <AnimatePresence initial={false} mode="popLayout">
                  {pages.map((entry, index) => (
                    <MotionContent key={JSON.stringify([index, entry.item?.id, entry.edges.map(({ from, to, kind, state }) => [from, to, kind, state])])}
                      data-inspector-page hidden={entry !== page}>
                      {entry.item ? (
                        <>
                          <ResourceDetails
                            item={entry.item}
                            links={entry === page ? dependents?.active?.links ?? entry.links : entry.links}
                            byId={byId}
                            icons={icons}
                            onResource={onResource}
                            onEdges={onEdges}
                            changeRules={changeRules}
                          />
                          {entry.item.node && resourceWorkflows && <ResourceWorkflows {...resourceWorkflows} id={entry.item.node.id} />}
                        </>
                      ) : (
                        <EdgeDetails edges={entry.edges} byId={byId} icons={icons} onResource={onResource} />
                      )}
                    </MotionContent>
                  ))}
                </AnimatePresence>
              </Box>
            </RadixDialog.Content>
          </Dialog>
        )}
      </Dock>}
    </AnimatePresence>
  )
}

function ResourceWorkflows({ forResource, onSelect, id }: ResourceWorkflowLinks & { id: string }) {
  const workflows = forResource(id)
  if (!workflows.length) return null

  return (
    <section aria-label="Resource cost workflows" className="mt-2 border-t pt-1.5">
      <h3 className="px-1 text-xs font-semibold">Cost workflows</h3>
      {workflows.map((entry) => (
        <Button key={entry.id} type="button" size="sm" variant="ghost" className="h-7 w-full min-w-0 justify-start px-1 text-left text-xs" title={entry.label}
          onClick={() => onSelect(entry.id)}>
          <span className="truncate">{entry.label}</span>
        </Button>
      ))}
    </section>
  )
}
