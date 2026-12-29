import { AnimatePresence, m } from 'motion/react'
import type { ComponentProps, ReactNode, RefObject } from 'react'
import { memo, useState } from 'react'
import type { Topology } from '../../lib/graph.types'
import { contentVariants, useMotionTransition } from '../../lib/motion'
import { Box } from '../../ui/box'
import { Button } from '../../ui/button'
import { ChangeSummary } from './change-summary'
import { ConnectionLegend } from './connection-legend'
import { DiagramCanvas } from './diagram-canvas'
import { MapControls } from './map-controls'
import { Toolbar } from './toolbar'

type DiagramProps = {
  stage: {
    ref: RefObject<HTMLElement | null>
    'aria-busy': boolean
    'data-inspecting': boolean
  }
  isEmpty: boolean
  noFlow: boolean
  layoutFailed: boolean
  retryLayout: () => void
  legend: ComponentProps<typeof ConnectionLegend>
  canvas?: ComponentProps<typeof DiagramCanvas>
  resourceChanges: Pick<ComponentProps<typeof ChangeSummary>, 'available' | 'selected' | 'onResource' | 'edges'>
  toolbar: Omit<ComponentProps<typeof Toolbar>, 'setTopology' | 'onClearWorkflow' | 'costControl' | 'inert'>
  mapControls: ComponentProps<typeof MapControls>
  onTopologyChange: (side: Topology) => void
  onClearWorkflow?: () => void
  inspector: ReactNode
  inspectorModal: boolean
  costs?: ReactNode
  costControl?: ComponentProps<typeof Toolbar>['costControl']
  costMaximized: boolean
}

export const diagramStageClass =
  'relative min-h-0 min-w-0 flex-1 overflow-hidden bg-background bg-[radial-gradient(var(--diagram-grid)_.8px,transparent_.8px)] bg-[length:20px_20px] data-[inspecting=true]:bg-[radial-gradient(var(--diagram-grid-inspecting)_.8px,transparent_.8px)] text-foreground'

const stageStyles = {
  empty: 'pointer-events-none absolute inset-x-4 top-[42%] space-y-1.5 text-center text-xs text-muted-foreground',
}

// The stage can update independently of the React Flow nodes and edges.
const MemoizedDiagramCanvas = memo(DiagramCanvas)

export function Diagram({
  stage, isEmpty, noFlow, layoutFailed, retryLayout, legend, canvas, resourceChanges, toolbar, mapControls,
  onTopologyChange, onClearWorkflow, inspector, inspectorModal, costs, costControl, costMaximized,
}: DiagramProps) {
  const [hoveredResource, setHoveredResource] = useState<string>()
  const representatives = canvas?.scene.current.representatives
  const hoveredItem = hoveredResource === undefined ? undefined : representatives?.get(hoveredResource)
  const transition = useMotionTransition('content')
  const emptyMessage = onClearWorkflow ? 'No workflow resources in this snapshot.'
    : noFlow ? 'No configured connections' : 'This file contains no resources.'
  const layingOut = !canvas && stage['aria-busy'] && !isEmpty && !noFlow

  return (
    <Box className="report-workspace" data-cost-maximized={costMaximized}>
      <Toolbar {...toolbar} setTopology={onTopologyChange} onClearWorkflow={onClearWorkflow}
        costControl={costControl} inert={inspectorModal} />
      <Box className="report-diagram-row relative flex min-h-0 min-w-0 flex-1" inert={costMaximized}>
        <Box as="main" id="stage" aria-label="Interactive infrastructure diagram" className={diagramStageClass + ' cursor-grab touch-none'} inert={inspectorModal} {...stage}>
          {canvas && <MemoizedDiagramCanvas {...canvas} hoveredItem={hoveredItem} />}
          <ChangeSummary resources={toolbar.report.nodes} changeRules={toolbar.report.changeRules} icons={toolbar.icons}
            onHover={setHoveredResource} {...resourceChanges} />
          <AnimatePresence initial={false}>
            {(layoutFailed || isEmpty || noFlow || layingOut) && (
              <m.div key={layoutFailed ? 'layout-error' : layingOut ? 'loading' : emptyMessage}
                className={stageStyles.empty} variants={contentVariants} initial="initial"
                animate="visible" exit="exit" transition={transition}>
                <p id={layoutFailed || layingOut ? undefined : 'empty'} role={layoutFailed ? 'alert' : 'status'}>
                  {layoutFailed ? 'The diagram layout could not be calculated.' : layingOut ? 'Laying out resources…' : emptyMessage}
                </p>
                {layoutFailed ? <Button type="button" size="xs" variant="outline" className="pointer-events-auto" onClick={retryLayout}>Retry layout</Button>
                  : noFlow && <Button type="button" size="xs" variant="outline" className="pointer-events-auto"
                    onClick={() => toolbar.setMode('infra')}>View infrastructure</Button>}
              </m.div>
            )}
          </AnimatePresence>
        </Box>
        {inspector}
      </Box>
      {costs}
      <MapControls {...mapControls} inert={inspectorModal} disabled={costMaximized || mapControls.disabled}>
        {!isEmpty && <ConnectionLegend {...legend} />}
      </MapControls>
    </Box>
  )
}
