import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { beforeEach, expect, it, vi } from 'vitest'
import { server } from '../../test/mocks/server'
import { renderWithProviders } from '../../test/testUtils'
import BgpLiveRoutesPage from './BgpLiveRoutesPage'

const established = (name: string, ...families: object[]) => ({ name, remoteAs: 65002, state: 'Established', shutDown: false, families })
const ipv4 = { name: 'ipv4Unicast', received: 2, sent: 1 }
const ipv6 = { name: 'ipv6Unicast', received: 1, sent: 1 }
const ROUTE = { prefix: '198.51.100.0/24', weight: 32768, path: '', origin: 'i' }

const asked = vi.fn()
const showNeighbors = (neighbors: object[], vrf: string | null = null) =>
  server.use(
    http.get('/api/protocols/bgp/neighbors', ({ request }) =>
      HttpResponse.json({ neighbors: new URL(request.url).searchParams.get('vrf') === vrf ? neighbors : [] }),
    ),
  )
const showRoutes = (body: object, status = 200) =>
  server.use(
    http.get('/api/protocols/bgp/routes', ({ request }) => {
      asked(Object.fromEntries(new URL(request.url).searchParams))
      return HttpResponse.json(body, { status })
    }),
  )
const render = (query = '') => renderWithProviders(<BgpLiveRoutesPage />, { route: `/protocols/bgp/live-routes${query}` })
const choose = async (label: string, option: string) =>
  userEvent.selectOptions(await screen.findByRole('combobox', { name: label }), option)
const rows = () =>
  screen
    .getAllByRole('row')
    .slice(1)
    .map((row) =>
      within(row)
        .getAllByRole('cell')
        .map((cell) => cell.textContent),
    )

beforeEach(() => {
  asked.mockClear()
  server.use(
    http.get('/api/config/tree', ({ request }) =>
      HttpResponse.json({ data: new URL(request.url).searchParams.get('path') === 'vrf' ? { name: { red: { table: '100' } } } : {} }),
    ),
  )
  showNeighbors([established('192.0.2.2', ipv4, ipv6), { ...established('192.0.2.3'), state: 'Active' }])
})

it('shows what the router advertises, and what it gets', async () => {
  showRoutes({ routes: [ROUTE, { ...ROUTE, prefix: '2.0.0.0/8', nextHop: '192.0.2.9', metric: 0, path: '65009 65010', origin: '?' }] })
  render()
  await choose('Neighbor', '192.0.2.2')
  await screen.findByText('198.51.100.0/24')
  expect(rows()).toEqual([
    ['2.0.0.0/8', '192.0.2.9', '65009 65010', '0', '', 'Incomplete'],
    ['198.51.100.0/24', 'this router', '—', '', '', 'IGP'],
  ])
  expect(asked.mock.calls).toEqual([[{ neighbor: '192.0.2.2', family: 'ipv4', kind: 'advertised' }]])

  showRoutes({ routes: [{ ...ROUTE, prefix: '2001:db8::/32', nextHop: 'eth1', localPref: 200, weight: 5, best: true }] })
  await choose('Address family', 'IPv6')
  await choose('Routes', 'Accepted from the neighbor')
  await screen.findByText('5')
  expect(rows()).toEqual([['2001:db8::/32 *', 'eth1', '—', '', '200', '5', 'IGP']])
  expect(asked).toHaveBeenLastCalledWith({ neighbor: '192.0.2.2', family: 'ipv6', kind: 'accepted' })
})

it('asks in the VRF', async () => {
  showNeighbors([established('192.0.2.9', ipv4)], 'red')
  showRoutes({ routes: [], sendsDefault: true })
  render('?neighbor=192.0.2.9')
  expect(await screen.findByText('The router has no BGP neighbors.')).toBeInTheDocument()
  await choose('VRF', 'red')
  expect(await screen.findByText('No routes.')).toBeInTheDocument()
  expect(screen.getByText(/also announces a default route/)).toBeInTheDocument()
  expect(asked.mock.calls).toEqual([[{ vrf: 'red', neighbor: '192.0.2.9', family: 'ipv4', kind: 'advertised' }]])
})

it('says why there are no routes to show', async () => {
  showRoutes({ routes: [], notKept: true })
  showNeighbors([
    established('192.0.2.2', ipv4),
    { ...established('192.0.2.3'), state: 'Active' },
    established('192.0.2.4', { name: 'l2VpnEvpn', received: 1 }),
    established('192.0.2.5', { ...ipv4, received: 948213 }),
  ])
  render('?neighbor=192.0.2.2&routes=received')
  expect(await screen.findByText(/switch on “Keep received routes”/)).toBeInTheDocument()
  await choose('Neighbor', '192.0.2.3')
  expect(screen.getByText(/isn't connected/)).toBeInTheDocument()
  await choose('Neighbor', '192.0.2.4')
  expect(screen.getByText(/neither IPv4 nor IPv6 unicast/)).toBeInTheDocument()
  asked.mockClear()
  await choose('Neighbor', '192.0.2.5')
  expect(screen.getByText(/948,213 routes are too many/)).toBeInTheDocument()
  expect(asked).not.toHaveBeenCalled()
})

it('tells failures apart', async () => {
  showRoutes({ error: 'unreachable' }, 502)
  const { unmount } = render('?neighbor=192.0.2.2')
  expect(await screen.findByText('Failed to load the routes.')).toBeInTheDocument()
  unmount()
  server.use(http.get('/api/protocols/bgp/neighbors', () => HttpResponse.json({ error: 'unreachable' }, { status: 502 })))
  render()
  expect(await screen.findByText('Failed to load the BGP neighbors.')).toBeInTheDocument()
})
