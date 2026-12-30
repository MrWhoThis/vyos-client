import { getBgpNeighbors, getBgpRoutes, type BgpRoutesQuery } from '../lib/vyosApi'
import { useLiveState } from './useLiveState'

/** The live BGP neighbors in a VRF, or with '' those of the router itself. */
export function useBgpNeighbors(vrf: string) {
  return useLiveState({ queryKey: ['bgp-neighbors', vrf], queryFn: () => getBgpNeighbors(vrf) })
}

/** The live routes of a neighbor. They can be many, so they only refresh with
 * the button and after a commit. */
export function useBgpRoutes(query: BgpRoutesQuery, enabled: boolean) {
  return useLiveState({
    queryKey: ['bgp-routes', query],
    queryFn: () => getBgpRoutes(query),
    enabled,
    refetchInterval: false,
  })
}
