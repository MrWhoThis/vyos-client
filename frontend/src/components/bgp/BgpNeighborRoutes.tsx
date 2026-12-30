import { Alert, Stack, Text } from '@mantine/core'
import { useBgpRoutes } from '../../hooks/useBgpRoutes'
import { compareNames, compareNumbers, compareStrings } from '../../lib/sortable'
import type { BgpRoute, BgpRoutesQuery } from '../../lib/vyosApi'
import type { Column } from '../DataTable'
import FilteredTable from '../FilteredTable'
import StatusPanel from '../StatusPanel'

/** A neighbor with the routes of the whole internet has about a million. The
 * router would need too long, and the page too much memory. */
const MAX_ROUTES = 50_000

const ORIGINS = { i: 'IGP', e: 'EGP', '?': 'Incomplete' }

const number = (label: string, key: 'metric' | 'localPref' | 'weight'): Column<Row> => ({
  label,
  render: (route) => route[key],
  compare: (a, b) => compareNumbers(a[key] ?? -1, b[key] ?? -1),
})

/** A prefix can have several routes, so its place in the list is the key. */
type Row = BgpRoute & { index: number }

const nextHopOf = (route: BgpRoute) => route.nextHop ?? 'this router'

const columns: Column<Row>[] = [
  {
    label: 'Prefix',
    render: ({ prefix, best }) => `${prefix}${best ? ' *' : ''}`,
    compare: (a, b) => compareNames(a.prefix, b.prefix),
    mono: true,
  },
  { label: 'Next hop', render: nextHopOf, compare: (a, b) => compareNames(nextHopOf(a), nextHopOf(b)), mono: true },
  { label: 'AS path', render: ({ path }) => path || '—', compare: (a, b) => compareStrings(a.path, b.path), mono: true },
  number('Metric', 'metric'),
  number('Local preference', 'localPref'),
]
const weight = number('Weight', 'weight')
const origin: Column<Row> = {
  label: 'Origin',
  render: (route) => ORIGINS[route.origin],
  compare: (a, b) => compareStrings(ORIGINS[a.origin], ORIGINS[b.origin]),
}

interface BgpNeighborRoutesProps {
  query: BgpRoutesQuery
  title: string
  /** How many there are at least, from the state of the neighbor. */
  count: number
}

/** The live routes from or to a BGP neighbor. */
export default function BgpNeighborRoutes({ query, title, count }: BgpNeighborRoutesProps) {
  const isTooLong = count > MAX_ROUTES
  const routes = useBgpRoutes(query, !isTooLong)

  if (isTooLong) {
    return (
      <Alert color="yellow" py="xs">
        {count.toLocaleString('en')} routes are too many to show here. Use “show bgp” on the router, for example with a
        single prefix.
      </Alert>
    )
  }
  return (
    <StatusPanel
      query={routes}
      title={title}
      help={query.kind === 'accepted' ? 'A * marks the routes that BGP uses. Others have a better route.' : undefined}
      error="Failed to load the routes."
    >
      {({ routes, sendsDefault, notKept }) =>
        notKept ? (
          <Alert color="yellow" py="xs">
            The router only keeps the routes that pass the filters. To see the others, switch on “Keep received routes”
            for the neighbor or its peer group.
          </Alert>
        ) : (
          <Stack gap="xs">
            {sendsDefault && (
              <Text size="sm">The router also announces a default route to this neighbor. It isn't in the list.</Text>
            )}
            <Text size="xs" c="dimmed">
              {routes.length.toLocaleString('en')} {routes.length === 1 ? 'route' : 'routes'}
            </Text>
            <FilteredTable
              rows={routes.map((route, index): Row => ({ ...route, index }))}
              rowKey={(route) => String(route.index)}
              columns={query.kind === 'advertised' ? [...columns, origin] : [...columns, weight, origin]}
              filterBy={(route) => [route.prefix, nextHopOf(route), route.path]}
              filterPlaceholder="Part of a prefix, next hop or AS path"
              empty="No routes."
            />
          </Stack>
        )
      }
    </StatusPanel>
  )
}
