package vyos

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// BGPRoute is a route that a BGP neighbor gets from the router or sends to it.
type BGPRoute struct {
	Prefix string `json:"prefix"`
	// NextHop is an address, or the interface of a neighbor that is
	// configured by its interface. Empty if it is the router itself.
	NextHop string `json:"nextHop,omitempty"`
	// Metric is the MED. Nil if the route has none.
	Metric *int64 `json:"metric,omitempty"`
	// LocalPref is nil for a route from or to another AS.
	LocalPref *int64 `json:"localPref,omitempty"`
	Weight    int64  `json:"weight"`
	// Path has the AS numbers, the neighbor's first: "65002 65010".
	Path string `json:"path"`
	// Origin is "i" (IGP), "e" (EGP) or "?" (incomplete).
	Origin string `json:"origin"`
	// Best is whether BGP uses the route. Only known for accepted ones.
	Best bool `json:"best,omitempty"`
}

// BGPRoutes is the answer of ShowBGPNeighborRoutes.
type BGPRoutes struct {
	Routes []BGPRoute `json:"routes"`
	// SendsDefault is whether the router announces a default route because of
	// default-originate. FRR doesn't list that one.
	SendsDefault bool `json:"sendsDefault,omitempty"`
	// NotKept is whether the router can't tell, because it only keeps what
	// the filters let through (no soft-reconfiguration inbound).
	NotKept bool `json:"notKept,omitempty"`
}

// ErrNoSuchBGPNeighbor is returned if the router doesn't know the neighbor, or
// exchanges no routes of the address family with it.
var ErrNoSuchBGPNeighbor = errors.New("no such neighbor or address family")

// bgpRouteKinds are the words of the CLI for them.
var bgpRouteKinds = map[string]string{
	"advertised": "advertised-routes",
	"accepted":   "routes",
	"received":   "received-routes",
	"rejected":   "filtered-routes",
}

// BGPRoutesQuery says which routes ShowBGPNeighborRoutes returns.
type BGPRoutesQuery struct {
	// VRF is empty for the router itself.
	VRF string
	// Neighbor is an address or an interface.
	Neighbor string
	// Family is "ipv4" or "ipv6", for the unicast routes.
	Family string
	// Kind is "advertised", or from the neighbor "accepted" by the filters,
	// "received" before them, or "rejected" by them.
	Kind string
}

func (q BGPRoutesQuery) command() ([]string, error) {
	command := []string{"bgp"}
	if q.VRF != "" {
		if !IsVRFName(q.VRF) {
			return nil, fmt.Errorf("vyos: invalid VRF name %q", q.VRF)
		}
		command = append(command, "vrf", q.VRF)
	}
	if q.Family != "ipv4" && q.Family != "ipv6" {
		return nil, fmt.Errorf("vyos: invalid address family %q", q.Family)
	}
	if address, err := netip.ParseAddr(q.Neighbor); (err != nil || address.Zone() != "") && !IsInterfaceName(q.Neighbor) {
		return nil, fmt.Errorf("vyos: invalid BGP neighbor %q", q.Neighbor)
	}
	kind, ok := bgpRouteKinds[q.Kind]
	if !ok {
		return nil, fmt.Errorf("vyos: invalid kind of BGP routes %q", q.Kind)
	}
	return append(command, q.Family, "neighbors", q.Neighbor, kind), nil
}

// Valid reports whether ShowBGPNeighborRoutes accepts the query.
func (q BGPRoutesQuery) Valid() bool {
	_, err := q.command()
	return err == nil
}

// ShowBGPNeighborRoutes returns the routes in the order of the router. VyOS
// has no JSON for these commands.
func (c *Client) ShowBGPNeighborRoutes(ctx context.Context, query BGPRoutesQuery) (BGPRoutes, error) {
	command, err := query.command()
	if err != nil {
		return BGPRoutes{}, err
	}
	text, err := c.Show(ctx, command)
	message := text
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		message = apiErr.Message
	}
	message = strings.TrimSpace(message)
	switch {
	case strings.HasPrefix(message, "% Inbound soft reconfiguration not enabled"):
		return BGPRoutes{Routes: []BGPRoute{}, NotKept: true}, nil
	case bgpUnknownPattern.MatchString(message):
		return BGPRoutes{}, ErrNoSuchBGPNeighbor
	case err != nil:
		return BGPRoutes{}, err
	}

	routes, err := parseBGPRoutes(text)
	if err != nil {
		return BGPRoutes{}, err
	}
	if query.Kind == "advertised" {
		// FRR writes a route once for every path that it knows to the prefix.
		routes = slices.CompactFunc(routes, equalBGPRoutes)
	}
	if query.Kind != "accepted" {
		for i := range routes {
			routes[i].Best = false // FRR marks all of them.
		}
	}
	return BGPRoutes{Routes: routes, SendsDefault: strings.Contains(text, "Originating default network ")}, nil
}

var (
	bgpUnknownPattern = regexp.MustCompile(`^(% )?(No such neighbor|BGP instance not found|View/Vrf .*is unknown)`)
	// What FRR adds to a next hop: "192.0.2.1(name)", "192.0.2.1@12<".
	bgpNextHopSuffix = regexp.MustCompile(`(\(.*\))?(@[^<]*)?<?$`)
)

func equalBGPRoutes(a, b BGPRoute) bool {
	same := func(a, b *int64) bool { return a == b || a != nil && b != nil && *a == *b }
	return a.Prefix == b.Prefix && a.NextHop == b.NextHop && a.Path == b.Path && a.Origin == b.Origin &&
		a.Weight == b.Weight && same(a.Metric, b.Metric) && same(a.LocalPref, b.LocalPref)
}

// parseBGPRoutes reads the table that FRR writes for the routes of a neighbor.
// Without routes, there is no table.
//
//	    Network          Next Hop            Metric LocPrf Weight Path
//	*>  198.51.100.0/24  0.0.0.0                 50         32768 ?
//	*>  2001:db8:a::/48  2001:db8::1
//	                                              0             0 65002 i
func parseBGPRoutes(text string) ([]BGPRoute, error) {
	routes := []BGPRoute{}
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	header := slices.IndexFunc(lines, func(line string) bool {
		return strings.Join(strings.Fields(line), " ") == "Network Next Hop Metric LocPrf Weight Path"
	})
	if header < 0 {
		message := strings.TrimSpace(text)
		if message == "" || strings.HasPrefix(message, "BGP table version is") || strings.HasPrefix(message, "No BGP prefixes displayed") {
			return routes, nil
		}
		message, _, _ = strings.Cut(message, "\n")
		return nil, fmt.Errorf("vyos: unexpected BGP routes: %q", message)
	}

	prefix := ""
	lines = lines[header+1:]
	for len(lines) > 0 && strings.TrimSpace(lines[0]) != "" {
		var route BGPRoute
		var err error
		route, lines, err = parseBGPRoute(lines, prefix)
		if err != nil {
			return nil, err
		}
		prefix = route.Prefix
		routes = append(routes, route)
	}
	return routes, nil
}

const (
	// The columns "Metric", "LocPrf" and "Weight" after that of the next hop.
	bgpNextHopWidth = 16
	bgpMetricWidth  = 10
	bgpNumberWidth  = 7
	// Where a line goes on after a prefix or next hop that is too long.
	bgpWrappedNextHop = 20
	bgpWrappedMetric  = 38
)

// parseBGPRoute reads the first route of lines, and returns the lines after
// it. A further route to the same prefix has none of its own.
func parseBGPRoute(lines []string, prefix string) (BGPRoute, []string, error) {
	line := lines[0]
	fail := func() (BGPRoute, []string, error) {
		return BGPRoute{}, nil, fmt.Errorf("vyos: unexpected BGP route: %q", line)
	}
	next := func() string {
		lines = lines[1:]
		if len(lines) == 0 {
			return ""
		}
		return lines[0]
	}

	// The status is up to four characters wide. Received routes are one
	// column further left than the others.
	if len(line) < 6 {
		return fail()
	}
	route := BGPRoute{Prefix: prefix, Best: strings.Contains(line[:4], ">")}
	column := 4
	if line[column] == ' ' {
		column++
	}
	current := line
	if current[column] != ' ' {
		route.Prefix, _, _ = strings.Cut(current[column:], " ")
		column += len(route.Prefix)
		if strings.TrimSpace(current[column:]) == "" {
			current, column = next(), bgpWrappedNextHop
		}
	}
	if _, err := netip.ParsePrefix(route.Prefix); err != nil || len(current) <= column {
		return fail()
	}

	column += len(current[column:]) - len(strings.TrimLeft(current[column:], " "))
	nextHop, _, _ := strings.Cut(current[column:], " ")
	if nextHop == "" {
		return fail()
	}
	if strings.TrimSpace(current[column+len(nextHop):]) == "" {
		current, column = next(), bgpWrappedMetric
	} else {
		column += bgpNextHopWidth
	}
	lines = lines[min(1, len(lines)):]
	route.NextHop = bgpNextHopSuffix.ReplaceAllString(nextHop, "")
	if address, err := netip.ParseAddr(route.NextHop); err == nil && address.IsUnspecified() {
		route.NextHop = ""
	}

	// The numbers can be missing, so only their columns tell them apart.
	if len(current) < column+bgpMetricWidth+bgpNumberWidth {
		return fail()
	}
	var ok bool
	if route.Metric, ok = parseBGPNumber(current[column : column+bgpMetricWidth]); !ok {
		return fail()
	}
	rest := current[column+bgpMetricWidth:]
	if strings.TrimSpace(rest[:bgpNumberWidth]) == "" {
		rest = rest[bgpNumberWidth:]
	} else {
		// A high one is wider than its column.
		var number string
		number, rest, _ = strings.Cut(strings.TrimLeft(rest, " "), " ")
		if route.LocalPref, ok = parseBGPNumber(number); !ok {
			return fail()
		}
	}
	number, path, _ := strings.Cut(strings.TrimLeft(rest, " "), " ")
	weight, ok := parseBGPNumber(number)
	path = strings.TrimSpace(path)
	if !ok || weight == nil || path == "" {
		return fail()
	}
	route.Weight = *weight
	route.Path, route.Origin = strings.TrimSpace(path[:len(path)-1]), path[len(path)-1:]
	if !strings.Contains("ie?", route.Origin) {
		return fail()
	}
	return route, lines, nil
}

// parseBGPNumber returns nil for an empty column.
func parseBGPNumber(text string) (*int64, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, true
	}
	number, err := strconv.ParseInt(text, 10, 64)
	return &number, err == nil
}
