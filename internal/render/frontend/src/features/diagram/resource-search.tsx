import { Filter, Search, X } from 'lucide-react'
import { useLayoutEffect, useRef, type KeyboardEvent, type ReactNode } from 'react'
import { ServiceIcon } from '../../components/service-icon'
import { countLabel, serviceIconSrc } from '../../lib/graph-view'
import { cn } from '../../lib/utils'
import { overlayPanelClass } from '../../components/overlay-styles'
import { Box } from '../../ui/box'
import { Button } from '../../ui/button'
import { Checkbox } from '../../ui/checkbox'
import { Icon } from '../../ui/icon'
import { Input } from '../../ui/input'
import { Label } from '../../ui/label'
import { Text } from '../../ui/text'
import { searchFacets } from './search-resources'
import { useToolbar } from './use-toolbar'

const styles = {
  search: 'min-w-0 min-[700px]:relative min-[700px]:w-full min-[700px]:max-w-xs',
  searchControls: 'search-controls flex items-center gap-1 max-[700px]:absolute max-[700px]:inset-x-2 max-[700px]:top-full max-[700px]:mt-1 max-[700px]:rounded-md max-[700px]:border max-[700px]:bg-card max-[700px]:p-1 max-[700px]:shadow-panel',
  searchField: 'relative min-w-0 flex-1',
  searchLabel: 'sr-only',
  searchIcon: 'pointer-events-none absolute top-1/2 left-2 size-4 -translate-y-1/2 text-muted-foreground',
  searchInput: 'h-8 bg-background pr-7 pl-7 text-sm [&::-webkit-search-cancel-button]:hidden',
  clearSearch: 'absolute right-0.5 top-1/2 -translate-y-1/2 text-muted-foreground',
  searchFilterButton: 'h-8 gap-1 px-2 text-xs has-[>svg]:px-2',
  searchPanel:
    cn(overlayPanelClass, 'top-full right-0 mt-1 max-h-[min(55dvh,calc(100dvh-8rem))] min-[700px]:w-full min-[700px]:min-w-64 max-[700px]:inset-x-2 max-[700px]:top-[calc(100%+2.9rem)]'),
  searchFilterHeader: 'sticky top-0 z-10 flex min-h-9 items-center justify-between gap-2 border-b bg-card px-2.5',
  searchFacet: 'mx-2.5 my-1.5 min-w-0 border-b pb-1 last:border-0',
  searchFacetTitle: 'px-1 text-xs font-semibold text-muted-foreground',
  searchFacetRow: 'flex min-h-7 items-center gap-2 rounded-sm px-1 hover:bg-accent/70',
  searchFacetLabel: 'flex min-w-0 flex-1 cursor-pointer items-center gap-2 py-1 text-xs [&_.service-icon]:size-4',
  result:
    'grid h-8 w-full grid-cols-[1rem_minmax(0,1fr)_auto] items-center gap-2 rounded-none px-2.5 text-left text-xs focus-visible:ring-inset [&_.service-icon]:size-4',
  resultDescription: 'max-w-24 truncate text-right text-[11px] text-muted-foreground',
}

const facetLabels = { service: 'Services', stack: 'Stacks', change: 'Changes' }

type ResourceSearchProps = ReturnType<typeof useToolbar>['searchProps']

export function ResourceSearch(props: ResourceSearchProps) {
  const { activeCount, filtersOpen, toggleFilters, clearFilters, showResults, search, facets, searchFilters, selectFilter, icons } = props
  return <DiagramSearch {...props}
    filterButton={
      <Button type="button" variant={activeCount || filtersOpen ? 'secondary' : 'ghost'} size="sm"
        className={styles.searchFilterButton} aria-label={activeCount ? `Search filters (${activeCount} active)` : 'Search filters'}
        title="Search filters" aria-controls="search-filters" aria-expanded={filtersOpen} onClick={toggleFilters}>
        <Icon icon={Filter} aria-hidden="true" />
        {activeCount > 0 && <span aria-hidden="true" className="tabular-nums">{activeCount}</span>}
      </Button>
    }
    filterPanel={
      <Box as="section" id="search-filters" aria-label="Search filters" data-motion-popover hidden={!filtersOpen} inert={!filtersOpen} className={styles.searchPanel}>
        <Box className={styles.searchFilterHeader}>
          <Button type="button" variant="ghost" size="sm" disabled={!activeCount} onClick={clearFilters}>Clear filters</Button>
          <Button type="button" variant="secondary" size="sm" onClick={() => {
            showResults()
            search.current?.focus()
          }}>Show results</Button>
        </Box>
        {searchFacets.map((facet) => facets[facet].length > 0 && (
          <fieldset key={facet} className={styles.searchFacet}>
            <legend className={styles.searchFacetTitle}>{facetLabels[facet]}</legend>
            {facets[facet].map(({ value, label, count, service }, index) => {
              const id = `search-filter-${facet}-${index}`
              return (
                <div key={value} className={styles.searchFacetRow}>
                  <Checkbox id={id} checked={searchFilters[facet]?.has(value) ?? false}
                    onCheckedChange={(checked) => selectFilter(facet, value, checked === true)} />
                  <Label htmlFor={id} className={styles.searchFacetLabel}>
                    {service && <ServiceIcon icon={serviceIconSrc(service, icons)} />}
                    <span className="min-w-0 flex-1 truncate" title={label}>{label}</span>
                    <span className="shrink-0 text-muted-foreground tabular-nums">{count}</span>
                  </Label>
                </div>
              )
            })}
          </fieldset>
        ))}
      </Box>
    } />
}

type SearchProps = Pick<ResourceSearchProps, 'search' | 'searchRoot' | 'query' | 'searching' | 'compactOpen' |
  'toggleSearch' | 'showResults' | 'changeQuery' | 'page' | 'offset' | 'total' | 'changePage'> & {
  label?: string
  maxLength?: number
  activeCount?: number
  icons?: ResourceSearchProps['icons']
  filterButton?: ReactNode
  filterPanel?: ReactNode
  clearFilters?: () => void
  results: (Omit<ResourceSearchProps['results'][number], 'service'> & {
    service?: ResourceSearchProps['results'][number]['service']
    icon?: ReactNode
  })[]
}

export function DiagramSearch({
  search, searchRoot, icons, query, searching, compactOpen, toggleSearch, activeCount = 0, clearFilters, showResults,
  changeQuery, page, offset, total, changePage, results, filterButton, filterPanel, maxLength, label = 'Search resources',
}: SearchProps) {
  const resultsRef = useRef<HTMLDivElement>(null)
  const focusSearch = useRef(false)
  const pendingFocus = useRef<'ArrowDown' | 'ArrowUp' | null>(null)
  const hasPrevious = page > 0
  const hasNext = offset + results.length < total
  const paged = hasPrevious || hasNext
  const goToPage = (index: number, focus: 'ArrowDown' | 'ArrowUp') => {
    pendingFocus.current = focus
    changePage(index)
  }
  const moveFocus = (key: 'ArrowDown' | 'ArrowUp', from?: EventTarget) => {
    const buttons = [...(resultsRef.current?.querySelectorAll<HTMLButtonElement>('button[data-resource]') ?? [])]
    const index = buttons.findIndex((button) => button === from)
    if (key === 'ArrowDown') {
      if (from && index === buttons.length - 1 && hasNext) goToPage(page + 1, key)
      else buttons[Math.min(index + 1, buttons.length - 1)]?.focus()
    } else if (index === 0) {
      if (hasPrevious) goToPage(page - 1, key)
      else search.current?.focus()
    } else buttons.at(index === -1 ? -1 : index - 1)?.focus()
  }

  useLayoutEffect(() => {
    if (compactOpen && focusSearch.current) {
      search.current?.focus()
      focusSearch.current = false
    }
    if (pendingFocus.current) {
      if (searching) moveFocus(pendingFocus.current)
      pendingFocus.current = null
    }
  }, [compactOpen, searching, page, search])

  const searchKeys = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.nativeEvent.isComposing) return
    if (event.key === 'Enter' && searching) {
      resultsRef.current?.querySelector<HTMLButtonElement>('button[data-resource]')?.click()
      event.preventDefault()
    }
    if ((event.key === 'ArrowDown' || event.key === 'ArrowUp') && (query.trim() || activeCount)) {
      if (searching) moveFocus(event.key)
      else {
        pendingFocus.current = event.key
        showResults()
      }
      event.preventDefault()
    }
  }

  let resultStatus = filterPanel ? 'No resources found.' : 'No results found.'
  if (paged) resultStatus = `${offset + 1}–${offset + results.length} of ${countLabel(total, 'result')}`
  else if (total) resultStatus = countLabel(total, 'result')

  return (
    <Box ref={searchRoot} className={styles.search}>
      <Button id="search-toggle" type="button" size="icon-sm" variant="ghost" className="min-[700px]:hidden"
        aria-label={label} title={label} aria-expanded={compactOpen} aria-controls="search-controls"
        onClick={() => {
          focusSearch.current = !compactOpen
          toggleSearch()
        }}>
        <Icon icon={Search} />
      </Button>
      <Box id="search-controls" data-open={compactOpen} className={cn(styles.searchControls, !compactOpen && 'max-[700px]:hidden')}>
        <Box className={styles.searchField}>
          <Label className={styles.searchLabel} htmlFor="search">{label}</Label>
          <Icon icon={Search} className={styles.searchIcon} aria-hidden="true" />
          <Input
            id="search"
            ref={search}
            type="search"
            value={query}
            maxLength={maxLength}
            placeholder={label + '…'}
            autoComplete="off"
            aria-controls="results"
            className={styles.searchInput}
            onInput={(event) => changeQuery(event.currentTarget.value)}
            onClick={showResults}
            onKeyDown={searchKeys}
          />
          {query && (
            <Button type="button" variant="ghost" size="icon-sm" className={styles.clearSearch} aria-label="Clear search"
              onClick={() => {
                changeQuery('')
                search.current?.focus()
              }}>
              <Icon icon={X} aria-hidden="true" />
            </Button>
          )}
        </Box>
        {filterButton}
      </Box>
      {filterPanel}
      <Box as="section" id="results" aria-label="Search results" ref={resultsRef} data-motion-popover hidden={!searching} inert={!searching}
        className={paged ? `${styles.searchPanel} scroll-pt-14` : styles.searchPanel}
        onKeyDown={(event) => {
          if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return
          if (!(event.target instanceof HTMLButtonElement) || !event.target.hasAttribute('data-resource')) return
          event.preventDefault()
          moveFocus(event.key, event.target)
        }}>
        {(searching || results.length > 0) && (
          <Box className={styles.searchFilterHeader}>
            <Text as="p" role="status" className="text-xs text-muted-foreground">
              {resultStatus}
            </Text>
            {paged && <Box className="flex gap-1">
              <Button type="button" variant="ghost" size="sm" disabled={!hasPrevious}
                onClick={() => goToPage(page - 1, 'ArrowDown')}>Previous</Button>
              <Button type="button" variant="ghost" size="sm" disabled={!hasNext}
                onClick={() => goToPage(page + 1, 'ArrowDown')}>Next</Button>
            </Box>}
          </Box>
        )}
        {results.map(({ id, name, context, title, service, icon, onClick }) => (
          <Button type="button" key={id} data-resource={id} variant="ghost" className={styles.result} onClick={onClick} title={title}>
            {icon ?? (icons && <ServiceIcon icon={serviceIconSrc(service, icons)} />)}
            <span className="truncate">{name}</span>
            <Text className={styles.resultDescription}>{context}</Text>
          </Button>
        ))}
        {searching && total === 0 && (
          <Box className="px-2.5 py-1.5 text-xs text-muted-foreground">
            {activeCount
              ? <Button type="button" size="sm" variant="ghost" className="h-7 px-2 text-xs" onClick={clearFilters}>Clear filters</Button>
              : filterPanel ? 'Try a resource name, type, or stack.' : 'Try a component, function, or endpoint.'}
          </Box>
        )}
      </Box>
    </Box>
  )
}
