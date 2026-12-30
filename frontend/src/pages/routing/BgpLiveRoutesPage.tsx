import { Alert, SimpleGrid } from '@mantine/core'
import { useSearchParams } from 'react-router-dom'
import BgpNeighborRoutes from '../../components/bgp/BgpNeighborRoutes'
import LoadState from '../../components/LoadState'
import VrfScope from '../../components/routing/VrfScope'
import SelectField from '../../components/SelectField'
import { useBgpNeighbors } from '../../hooks/useBgpRoutes'
import { bgpStatus } from '../../lib/routingNeighborState'
import type { BgpRouteKind } from '../../lib/vyosApi'

const KINDS: Record<BgpRouteKind, string> = {
  advertised: 'Advertised to the neighbor',
  accepted: 'Accepted from the neighbor',
  received: 'Received, before the filters',
  rejected: 'Rejected by the filters',
}
const OTHER_KINDS = Object.keys(KINDS).filter((kind) => kind !== 'advertised')

/** FRR's names of the address families whose routes the app can show. */
const FAMILIES = [
  { key: 'ipv4', name: 'ipv4Unicast', label: 'IPv4' },
  { key: 'ipv6', name: 'ipv6Unicast', label: 'IPv6' },
] as const

/** The routes that a BGP neighbor and the router exchange, also in a VRF. */
export default function BgpLiveRoutesPage() {
  return <VrfScope live>{(_, vrf) => <NeighborRoutes vrf={vrf} />}</VrfScope>
}

function NeighborRoutes({ vrf }: { vrf: string }) {
  const [params, setParams] = useSearchParams()
  const { data, isError } = useBgpNeighbors(vrf)
  const neighbors = data?.neighbors ?? []

  const neighbor = neighbors.find(({ name }) => name === params.get('neighbor'))
  const isEstablished = neighbor && bgpStatus(neighbor) === 'established'
  const families = FAMILIES.filter(({ name }) => neighbor?.families.some((family) => family.name === name))
  const family = families.find(({ key }) => key === params.get('family')) ?? families[0]
  const kind = (OTHER_KINDS.find((kind) => kind === params.get('routes')) ?? 'advertised') as BgpRouteKind
  const counts = neighbor?.families.find(({ name }) => name === family?.name)

  // The address of the page keeps the choice, like that of the VRF.
  const choose = (param: string) => (value: string) =>
    setParams((params) => {
      if (value) params.set(param, value)
      else params.delete(param)
      return params
    })

  return (
    <LoadState loaded={data !== undefined} isError={isError} error="Failed to load the BGP neighbors.">
      {neighbors.length === 0 ? (
        <Alert color="gray" py="xs">
          {vrf ? `The router has no BGP neighbors in the VRF ${vrf}.` : 'The router has no BGP neighbors.'}
        </Alert>
      ) : (
        <>
          <SimpleGrid cols={{ base: 1, sm: 3 }} spacing="xs" mb="md">
            <SelectField
              label="Neighbor"
              options={neighbors.map(({ name }) => name)}
              empty="Choose a neighbor"
              value={neighbor?.name ?? ''}
              onChange={choose('neighbor')}
            />
            {isEstablished && family && (
              <>
                <SelectField
                  label="Address family"
                  options={families.slice(1).map(({ key }) => key)}
                  labels={Object.fromEntries(families.map(({ key, label }) => [key, label]))}
                  empty={families[0].label}
                  value={family === families[0] ? '' : family.key}
                  onChange={choose('family')}
                />
                <SelectField
                  label="Routes"
                  options={OTHER_KINDS}
                  labels={KINDS}
                  empty={KINDS.advertised}
                  value={kind === 'advertised' ? '' : kind}
                  onChange={choose('routes')}
                />
              </>
            )}
          </SimpleGrid>
          {neighbor && !isEstablished && (
            <Alert color="yellow" py="xs">
              The neighbor isn't connected, so there are no routes from or to it.
            </Alert>
          )}
          {isEstablished && !family && (
            <Alert color="yellow" py="xs">
              The neighbor exchanges neither IPv4 nor IPv6 unicast routes. The app can't show others.
            </Alert>
          )}
          {isEstablished && family && (
            <BgpNeighborRoutes
              // The filter of the table must not carry over.
              key={`${neighbor.name} ${family.key} ${kind}`}
              query={{ vrf, neighbor: neighbor.name, family: family.key, kind }}
              title={`${family.label} routes`}
              count={(kind === 'advertised' ? counts?.sent : counts?.received) ?? 0}
            />
          )}
        </>
      )}
    </LoadState>
  )
}
