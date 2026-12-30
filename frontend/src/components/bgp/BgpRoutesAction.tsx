import { useNavigate } from 'react-router-dom'
import RowAction from '../RowAction'

/** Opens the live routes of a neighbor of the router itself. */
export default function BgpRoutesAction({ neighbor }: { neighbor: string }) {
  const navigate = useNavigate()
  return (
    <RowAction
      kind="routes"
      target={`BGP neighbor ${neighbor}`}
      onClick={() => void navigate(`/protocols/bgp/live-routes?${new URLSearchParams({ neighbor })}`)}
    />
  )
}
