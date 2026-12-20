import type { WorkflowPath } from '../features/costs/workflows'
import type { WorkflowCostShare } from '../features/costs/workflow-table'
import { workflowGraph } from '../features/costs/workflows'
import { useConnectionLegend } from '../features/diagram/connection-legend'
import type { InspectorOrigin, InspectorPage, OpenRelation, OpenResource } from '../features/inspector/use-inspector'
import type {
  Graph,
  GraphEdge,
  HierarchyItem,
  ServiceIcons,
  Topology,
  ViewMode,
} from '../lib/graph.types'

import { useCallback, useLayoutEffect, useMemo, useRef, useState } from 'react'
import type { LayoutAnchor } from '../features/diagram/layout/scene-motion'
import { cameraConfig, useCamera } from '../features/diagram/use-camera'
import { useDiagramLayout } from '../features/diagram/use-diagram-layout'
import { useInspector } from '../features/inspector/use-inspector'
import { activeEdges, buildHierarchy, collapsedServiceAncestor, defaultTopology, dependentTopology, downstreamDependencies, isCDKPreviewResource, isFlow, projectGraph, revealResource } from '../lib/graph-projection.ts'

const diagramElement = (
  root: HTMLElement | null,
  field: 'item' | 'toggle' | 'edge-id' | 'change-resource',
  value: string,
) => {
  if (!root) return
  return [...root.querySelectorAll<HTMLElement | SVGGElement>(`[data-${field}]`)].find(
    (element) => element.getAttribute(`data-${field}`) === value,
  )
}

const resourcePage = (item: HierarchyItem, edges: GraphEdge[]): InspectorPage => ({
  item,
  links: edges.filter((edge) => item.members.has(edge.from) || item.members.has(edge.to)),
  edges: [],
  focusId: item.group ? undefined : item.id,
})

export const useViewer = (baseGraph: Graph, icons: ServiceIcons, path?: WorkflowPath, usage?: ReadonlyMap<string, string[]>,
  heat?: ReadonlyMap<string, WorkflowCostShare>,
) => {
  const [selectedTopology, setTopology] = useState<Topology>(defaultTopology)
  const [selectedMode, setMode] = useState<ViewMode>(() =>
    baseGraph.previewProvider !== 'mixed' && activeEdges(baseGraph, defaultTopology).some(isFlow) ? 'flow' : 'infra',
  )
  const byId = useMemo(() => new Map(baseGraph.nodes.map((node) => [node.id, node])), [baseGraph])
  const changeRules = useMemo(() => baseGraph.changeRules &&
    new Map(baseGraph.changeRules.rules.map((rule) => [rule.id, rule])), [baseGraph.changeRules])
  const provider = useMemo(() => {
    if (baseGraph.previewProvider === 'aws-cdk') return baseGraph.cdkDiffMethod === 'change-set' ? 'AWS CDK · Change set' : 'AWS CDK · Template diff'
    if (baseGraph.previewProvider === 'pulumi') return 'Pulumi'
    if (baseGraph.previewProvider === 'terraform') return 'Terraform'
    if (baseGraph.previewProvider === 'mixed') return baseGraph.cdkDiffMethod === 'change-set' ? 'Multiple IaC projects · CDK change set' : 'Multiple IaC projects'
    const providers = new Set(baseGraph.nodes.flatMap(({ provider }) => provider ? [provider] : []))
    if (providers.size > 1) return 'Multiple providers'
    const name = providers.values().next().value
    return name === 'aws' ? 'AWS' : name
  }, [baseGraph])
  const [expansions, setExpansions] = useState<Record<string, ReadonlySet<string>>>({})
  const fitAfterLayout = useRef(false)
  const fittedPath = useRef<WorkflowPath | undefined>(undefined)
  const legendProps = useConnectionLegend()
  const { hiddenKinds, setKindVisible } = legendProps
  const stage = useRef<HTMLElement>(null)
  const search = useRef<HTMLInputElement>(null)
  const zoomLabel = useRef<HTMLOutputElement>(null)
  const reveal = useRef<{ id: string; fromChanges?: boolean } | null>(null)
  const toggleFocus = useRef<string | null>(null)
  const layoutAnchor = useRef<LayoutAnchor | null>(null)
  const restoreOrigin = useRef<InspectorOrigin | null>(null)
  const findOpener = (origin: InspectorOrigin | null) => {
    if (origin && typeof origin !== 'string') {
      if ('edge' in origin) return diagramElement(stage.current, 'edge-id', origin.edge)
      const row = diagramElement(stage.current, 'change-resource', origin.changeResource)
      if (row?.getClientRects().length) return row
      origin = origin.changeResource
    }
    if (origin === null) return
    const item = tree.resourceItems.get(origin) ?? tree.items.get(origin)
    const collapsed = collapsedServiceAncestor(item, expanded)
    const opener = diagramElement(stage.current, 'item', collapsed?.id ?? origin)
    if (opener) return opener
    for (let parent = collapsed?.parent ?? item?.parent; parent; parent = parent.parent) {
      const card = diagramElement(stage.current, 'item', parent.id)
      if (card) return card
    }
  }
  const inspector = useInspector((origin) => {
    const element = findOpener(origin)
    restoreOrigin.current = origin
    return element || (search.current?.offsetWidth ? search.current : document.getElementById('search-toggle'))
  })
  const { open } = inspector
  const selection = inspector.pages.at(-1)
  const selectedResource = selection?.item?.node
  const cdk = selectedResource ? isCDKPreviewResource(baseGraph.previewProvider, selectedResource) : false
  const [dependentScope, setDependentScope] = useState<{ id: string; topology: Topology }>()
  const showingDependents = dependentScope && selectedResource?.id === dependentScope.id && !path ? dependentScope : undefined
  const terraform = baseGraph.previewProvider === 'terraform'
  const hasDependencySnapshots = useMemo(() => terraform || baseGraph.edges.some(({ kind, state }) => kind === 'depends_on' && state),
    [baseGraph, terraform])
  const baseTopology = selectedMode === 'flow' && terraform ? 'after' : selectedTopology
  const topology = showingDependents?.topology ?? baseTopology
  const mode = showingDependents ? 'infra' : selectedMode
  const inspectInCurrentSnapshot = useCallback(() => {
    if (!showingDependents) return
    setTopology(showingDependents.topology)
    setMode('infra')
    setDependentScope(undefined)
  }, [showingDependents])
  const activePath = path?.side === topology ? path : undefined
  const graph = useMemo(() => activePath ? workflowGraph(baseGraph, activePath) : baseGraph, [baseGraph, activePath])
  const infra = useMemo(() => buildHierarchy(graph, topology, activePath ? 'workflow' : 'infra'), [graph, topology, activePath])
  const tree = useMemo(() => !activePath && mode === 'flow' ? buildHierarchy(graph, topology, 'flow') : infra, [activePath, graph, topology, mode, infra])
  const currentSelection = useMemo(() => selection?.item
    ? { ...selection, ...resourcePage(selection.item, tree.edges) }
    : selection, [selection, tree.edges])
  const dependents = useMemo(() => showingDependents
    ? { resourceId: showingDependents.id, ...downstreamDependencies(tree.edges, showingDependents.id) }
    : undefined, [showingDependents, tree.edges])
  const expansionKey = dependents ? `${topology}:dependents:${dependents.resourceId}` : `${topology}:${mode}`
  const initialExpanded = useMemo(() => {
    if (!dependents) return tree.initialExpanded
    const open = new Set(tree.initialExpanded)
    for (const id of [dependents.resourceId, ...dependents.nodes]) {
      for (let parent = tree.resourceItems.get(id)?.parent; parent && !open.has(parent.id); parent = parent.parent)
        open.add(parent.id)
    }
    return open
  }, [dependents, tree])
  const expanded = activePath ? initialExpanded : expansions[expansionKey] ?? initialExpanded
  const [detailsViewId, setDetailsViewId] = useState<string>()
  const [pendingItem, setPendingItem] = useState<InspectorPage>()
  const pointerTimer = useRef<number>(undefined)
  const cancelPointerOpen = useCallback(() => {
    window.clearTimeout(pointerTimer.current)
    setPendingItem(undefined)
  }, [])
  useLayoutEffect(() => {
    cancelPointerOpen()
    return () => window.clearTimeout(pointerTimer.current)
  }, [tree, cancelPointerOpen])
  const focusId = selection?.focusId
  const scopeId = selection?.item?.id ?? focusId
  const [isolatedId, setIsolatedId] = useState<string>()
  const detailsScope = activePath ? undefined : detailsViewId
  const isolatedScope = detailsScope ?? (!activePath && isolatedId === scopeId ? scopeId : undefined)
  const onlyConnections = Boolean(isolatedScope || dependents)
  const viewScope = dependents ? expansionKey : isolatedScope
  const fittedScope = useRef<string>(undefined)
  const serviceGroup = focusId ? collapsedServiceAncestor(tree.resourceItems.get(focusId), expanded) : undefined
  const projectedFocusId = dependents?.resourceId ?? isolatedScope ?? (!activePath && serviceGroup ? focusId : undefined)
  const visibleKinds = useMemo(() => activePath
    ? new Set([...hiddenKinds].filter((kind) => kind !== 'connects_to' && kind !== 'triggers'))
    : showingDependents ? new Set([...hiddenKinds].filter((kind) => kind !== 'depends_on')) : hiddenKinds,
  [activePath, hiddenKinds, showingDependents])
  const context = useMemo(
    () => projectGraph(tree, mode, visibleKinds, expanded),
    [tree, mode, visibleKinds, expanded],
  )
  const current = useMemo(
    () => projectedFocusId ? projectGraph(tree, mode, visibleKinds, expanded, projectedFocusId, dependents ?? onlyConnections) : context,
    [tree, mode, visibleKinds, expanded, projectedFocusId, dependents, onlyConnections, context],
  )
  const scopedGraph = useMemo(() => detailsScope || dependents
    ? { ...graph, nodes: graph.nodes.filter(({ id }) => current.representatives.has(id)) }
    : graph, [detailsScope, dependents, graph, current])
  const { scene, moveCard, layoutPending, layoutFailed, retryLayout } = useDiagramLayout(
    tree, current, context, onlyConnections ? undefined : projectedFocusId, layoutAnchor, Boolean(activePath),
  )
  const camera = useCamera(stage, zoomLabel, scene, Boolean(activePath), Boolean(dependents))

  useLayoutEffect(() => {
    if (!scene || scene.motion || scene.current !== current) return
    layoutAnchor.current = null
    if (activePath !== fittedPath.current || fitAfterLayout.current || viewScope !== fittedScope.current) {
      fitAfterLayout.current = false
      if (activePath !== fittedPath.current) reveal.current = null
      if (activePath) camera.frameWorkflow()
      else camera.fit()
    }
    fittedPath.current = activePath
    fittedScope.current = viewScope
    if (reveal.current) {
      const { id, fromChanges } = reveal.current
      reveal.current = null
      const position = scene.layout.positions.get(id)
      const panel = fromChanges ? stage.current?.querySelector<HTMLElement>('#change-summary') : undefined
      if (position) camera.center(position, scene.current.items.get(id)?.expanded ?? false, panel)
    }
    if (toggleFocus.current) {
      diagramElement(stage.current, 'toggle', toggleFocus.current)?.focus({ preventScroll: true })
      toggleFocus.current = null
    }
    if (restoreOrigin.current) {
      if (document.activeElement === search.current || document.activeElement === document.body)
        findOpener(restoreOrigin.current)?.focus({ preventScroll: true })
      restoreOrigin.current = null
    }
  }, [scene, current, selection, activePath, viewScope])

  const { flow } = camera
  const toggle = useCallback((id: string) => {
    cancelPointerOpen()
    toggleFocus.current = id
    layoutAnchor.current = { id }
    if (flow.current && stage.current) {
      const { x, y, zoom } = flow.current.getViewport()
      const { clientWidth, clientHeight } = stage.current
      const { mobileTopPadding: top, bottomPadding: pad } = cameraConfig
      layoutAnchor.current.viewport = {
        x: (pad - x) / zoom, y: (top - y) / zoom,
        width: (clientWidth - 2 * pad) / zoom, height: (clientHeight - top - pad) / zoom,
      }
    }
    setExpansions((previous) => {
      const next = new Set(previous[expansionKey] ?? initialExpanded)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return { ...previous, [expansionKey]: next }
    })
  }, [expansionKey, initialExpanded, cancelPointerOpen, flow])

  const revealOnDiagram = (id: string, center = true) => {
    const target = tree.resourceItems.has(id) ? tree : infra
    const key = target === tree && !showingDependents ? expansionKey : `${topology}:infra`
    const alreadyExpanded = expansions[key] ?? target.initialExpanded
    const next = new Set(alreadyExpanded)
    const itemId = revealResource(target, id, next)
    if (!itemId) return
    const item = target.items.get(itemId)!
    const group = collapsedServiceAncestor(item, next)
    if (target === tree && group && !current.items.has(itemId))
      layoutAnchor.current = { id: group.id }
    reveal.current = center ? { id: itemId } : null
    if (target !== tree) setMode('infra')
    if (next.size !== alreadyExpanded.size)
      setExpansions((previous) => ({ ...previous, [key]: next }))
    return item
  }

  const showResource: OpenResource = (id, trigger) => {
    cancelPointerOpen()
    const item = detailsScope
      ? tree.resourceItems.get(id) ?? infra.resourceItems.get(id)
      : revealOnDiagram(id)
    if (!item) return
    inspectInCurrentSnapshot()
    setIsolatedId(undefined)
    const page = resourcePage(item, tree.edges)
    if (trigger) inspector.navigate(page, trigger)
    else inspector.open(page, item.id)
  }

  const openChangedResource = (id: string) => {
    cancelPointerOpen()
    if (selection?.item?.node?.id === id) {
      inspector.close()
      return
    }
    const item = revealOnDiagram(id)
    if (!item) return
    reveal.current = { id: item.id, fromChanges: true }
    setDetailsViewId(undefined)
    setIsolatedId(undefined)
    open(resourcePage(item, tree.edges), { changeResource: id })
  }

  const sceneTree = scene?.tree
  const openItem = useCallback((id: string, action?: 'pointer' | 'connections') => {
    const item = sceneTree?.items.get(id)
    if (!sceneTree || !item) return
    cancelPointerOpen()
    const page = resourcePage(item, sceneTree.edges)
    const inspect = () => {
      if (id !== dependentScope?.id || action === 'connections') inspectInCurrentSnapshot()
      if (action === 'connections') setDetailsViewId(id)
      setIsolatedId(action !== 'connections' && !detailsScope && isolatedScope === id ? id : undefined)
      open(page, id)
    }
    if (action === 'pointer') {
      // Docking can move the card before the browser delivers the second click.
      setPendingItem(page)
      pointerTimer.current = window.setTimeout(() => {
        setPendingItem(undefined)
        inspect()
      }, 500)
    } else {
      inspect()
    }
  }, [sceneTree, open, detailsScope, isolatedScope, cancelPointerOpen, dependentScope?.id, inspectInCurrentSnapshot])
  const openEdges = useCallback((edges: GraphEdge[], edgeId: string) => {
    cancelPointerOpen()
    inspectInCurrentSnapshot()
    open({ edges, focusId: detailsScope ? focusId : isolatedScope ?? focusId }, { edge: edgeId })
  }, [open, focusId, detailsScope, isolatedScope, cancelPointerOpen, inspectInCurrentSnapshot])
  const navigateEdges: OpenRelation = (edge, trigger) => {
    cancelPointerOpen()
    inspectInCurrentSnapshot()
    const dependent = !isolatedScope && edge.kind === 'depends_on' ? revealOnDiagram(edge.from, false) : undefined
    inspector.navigate({ edges: [edge], focusId: detailsScope ? focusId : isolatedScope ?? (dependent ? edge.from : focusId) }, trigger)
  }
  const exitDetailsView = (keepInspector = false) => {
    cancelPointerOpen()
    setDependentScope(undefined)
    setDetailsViewId(undefined)
    setIsolatedId(undefined)
    if (!keepInspector) inspector.close()
  }

  return {
    diagramProps: {
      stage: {
        ref: stage,
        'aria-busy': layoutPending || Boolean(scene?.motion),
        'data-inspecting': Boolean(selection),
        'data-show-dependents': showingDependents ? '' : undefined,
      },
      legend: legendProps,
      layoutFailed,
      retryLayout,
      isEmpty: graph.nodes.length === 0,
      noFlow: !activePath && graph.nodes.length > 0 && mode === 'flow' && !tree.flowIDs.size,
      resourceChanges: {
        edges: infra.edges,
        available: infra.resourceItems,
        selected: (pendingItem ?? selection)?.item?.node?.id,
        onResource: openChangedResource,
      },
      canvas: scene && {
        flow: camera.flow,
        init: camera.init,
        showZoom: camera.showZoom,
        scene,
        moveCard,
        byId,
        icons,
        changeRules,
        selection: dependents ? currentSelection : pendingItem ?? currentSelection,
        dependents,
        onlyConnections,
        workflowPath: activePath,
        workflowUsage: usage,
        workflowHeat: activePath ? heat : undefined,
        toggle,
        onItem: openItem,
        canIsolate: !activePath,
        onEdges: openEdges,
      },
      toolbar: {
        graph: scopedGraph,
        report: baseGraph,
        icons,
        search,
        mode,
        setMode: (value: ViewMode) => {
          if (value === mode && !showingDependents) return
          setDependentScope(undefined)
          setIsolatedId(undefined)
          fitAfterLayout.current = true
          setMode(value)
        },
        dependencies: !visibleKinds.has('depends_on'),
        setDependencies: (visible: boolean) => {
          setDependentScope(undefined)
          setKindVisible('depends_on', visible)
        },
        topology,
        onExitDetailsView: detailsScope || dependents ? () => {
          exitDetailsView(Boolean(showingDependents))
          search.current?.focus()
        } : undefined,
        connectionScope: !activePath && !showingDependents && !detailsScope && scopeId && tree.items.has(scopeId) ? {
          checked: onlyConnections,
          change: (checked: boolean) => {
            cancelPointerOpen()
            setIsolatedId(checked ? scopeId : undefined)
          },
        } : undefined,
        onResource: showResource,
        inspecting: Boolean(selection),
      },
      mapControls: {
        provider,
        visible: current.representatives.size,
        total: baseGraph.nodes.length,
        omitted: baseGraph.omittedRelations,
        unrouted: scene?.routes.filter((route) => !route).length,
        disabled: !scene || !current.items.size,
        zoomLabel,
        zoom: camera.zoom,
        fit: camera.fit,
      },
    },
    setTopology: (value: Topology) => {
      if (value === topology && !showingDependents) return
      setDependentScope(undefined)
      setDetailsViewId(undefined)
      setIsolatedId(undefined)
      setTopology(value)
    },
    exitDetailsView,
    detailsProps: {
      inspector: {
        ...inspector,
        pages: currentSelection && currentSelection !== selection
          ? [...inspector.pages.slice(0, -1), currentSelection]
          : inspector.pages,
        back: () => {
          setDependentScope(undefined)
          inspector.back()
        },
        close: () => {
          cancelPointerOpen()
          setDependentScope(undefined)
          inspector.close()
        },
      },
      dependents: selectedResource && !path ? {
        active: dependents && {
          topology: hasDependencySnapshots || cdk ? topology : undefined,
          terraform, count: dependents.nodes.size,
          setTopology: hasDependencySnapshots && !cdk && selectedResource.change !== 'delete' && selectedResource.change !== 'create'
            ? (value: Topology) => {
              cancelPointerOpen()
              setDependentScope({ id: selectedResource.id, topology: value })
            }
            : undefined,
          links: [...dependents.edges].filter(({ to }) => to === selectedResource.id),
        },
        toggle: () => {
          cancelPointerOpen()
          reveal.current = null
          setDetailsViewId(undefined)
          setIsolatedId(undefined)
          setDependentScope(showingDependents ? undefined : {
            id: selectedResource.id,
            topology: hasDependencySnapshots || cdk ? dependentTopology(selectedResource.change, baseTopology, cdk) : baseTopology,
          })
        },
      } : undefined,
      byId, icons, changeRules, onResource: showResource, onEdges: navigateEdges,
    },
  }
}
