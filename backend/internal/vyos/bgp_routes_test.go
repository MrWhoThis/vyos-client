package vyos_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/walnuss0815/vyos-client/backend/internal/vyos"
)

// As FRR writes it, see show_adj_route_header in bgpd/bgp_route.c.
const (
	bgpRoutesIntro = `BGP table version is 7, local router ID is 192.0.2.1, vrf id 0
Default local pref 100, local AS 65001
Status codes:  s suppressed, d damped, h history, u unsorted, * valid, > best, = multipath,
               i internal, r RIB-failure, S Stale, R Removed
Nexthop codes: @NNN nexthop's vrf id, < announce-nh-self
Origin codes:  i - IGP, e - EGP, ? - incomplete
RPKI validation codes: V valid, I invalid, N Not found

`
	bgpRoutesHeader = "     Network          Next Hop            Metric LocPrf Weight Path\n"
)

func TestShowBGPNeighborRoutes(t *testing.T) {
	fake, c := newNeighborClient(t)
	// The router: IPv4 to another AS, one route with two paths, and one whose
	// prefix is too long for its column.
	fake.ShowOutputs["bgp ipv4 neighbors 192.0.2.2 advertised-routes"] = bgpRoutesIntro +
		"Originating default network 0.0.0.0/0\n\n" + bgpRoutesHeader +
		" *>  198.51.100.0/24  0.0.0.0                 50         32768 ?\n" +
		" *>  203.0.113.0/24   192.0.2.9(upstream)\n" +
		"                                                              0 65009 65010 i\n" +
		" *   203.0.113.0/24   192.0.2.9(upstream)\n" +
		"                                                              0 65009 65010 i\n" +
		" *>  203.0.113.128/25\n" +
		"                    192.0.2.9@12<   4294967295 100000      0 (65100) {65001,65002} e\n" +
		"\nTotal number of prefixes 3\n"
	// Two paths of the same neighbor to one prefix.
	fake.ShowOutputs["bgp vrf red ipv4 neighbors 192.0.2.2 routes"] = bgpRoutesIntro + bgpRoutesHeader +
		"V*>i 203.0.113.0/25   192.0.2.2                0    100      0 65002 i\n" +
		" * i                  192.0.2.3                0 4294967295      0 65002 i\n" +
		"\nDisplayed 1 routes and 9 total paths\n"
	// One column further left.
	fake.ShowOutputs["bgp ipv6 neighbors eth1 received-routes"] = bgpRoutesIntro + bgpRoutesHeader +
		" *> ::/0             fe80::1                                0 65002 i\n" +
		" *> 2001:db8:a::/48  2001:db8:ffff::1\n" +
		"                                               0             0 65002 i\n" +
		" *> 2001:db8:a:b::/64\n" +
		"                    eth1                                   0 65002 ?\n" +
		"\nTotal number of prefixes 3 (1 filtered)\n"

	for _, test := range []struct {
		query vyos.BGPRoutesQuery
		want  vyos.BGPRoutes
	}{
		{vyos.BGPRoutesQuery{Neighbor: "192.0.2.2", Family: "ipv4", Kind: "advertised"}, vyos.BGPRoutes{SendsDefault: true, Routes: []vyos.BGPRoute{
			{Prefix: "198.51.100.0/24", Metric: ptr(50), Weight: 32768, Origin: "?"},
			{Prefix: "203.0.113.0/24", NextHop: "192.0.2.9", Path: "65009 65010", Origin: "i"},
			{Prefix: "203.0.113.128/25", NextHop: "192.0.2.9", Metric: ptr(4294967295), LocalPref: ptr(100000), Path: "(65100) {65001,65002}", Origin: "e"},
		}}},
		{vyos.BGPRoutesQuery{VRF: "red", Neighbor: "192.0.2.2", Family: "ipv4", Kind: "accepted"}, vyos.BGPRoutes{Routes: []vyos.BGPRoute{
			{Prefix: "203.0.113.0/25", NextHop: "192.0.2.2", Metric: ptr(0), LocalPref: ptr(100), Path: "65002", Origin: "i", Best: true},
			{Prefix: "203.0.113.0/25", NextHop: "192.0.2.3", Metric: ptr(0), LocalPref: ptr(4294967295), Path: "65002", Origin: "i"},
		}}},
		{vyos.BGPRoutesQuery{Neighbor: "eth1", Family: "ipv6", Kind: "received"}, vyos.BGPRoutes{Routes: []vyos.BGPRoute{
			{Prefix: "::/0", NextHop: "fe80::1", Path: "65002", Origin: "i"},
			{Prefix: "2001:db8:a::/48", NextHop: "2001:db8:ffff::1", Metric: ptr(0), Path: "65002", Origin: "i"},
			{Prefix: "2001:db8:a:b::/64", NextHop: "eth1", Path: "65002", Origin: "?"},
		}}},
	} {
		got, err := c.ShowBGPNeighborRoutes(context.Background(), test.query)
		if err != nil || !reflect.DeepEqual(got, test.want) {
			t.Errorf("%+v:\n got %+v, %v\nwant %+v", test.query, got, err, test.want)
		}
	}
}

func TestShowBGPNeighborRoutes_None(t *testing.T) {
	fake, c := newNeighborClient(t)
	const key = "bgp ipv4 neighbors 192.0.2.2 filtered-routes"
	query := vyos.BGPRoutesQuery{Neighbor: "192.0.2.2", Family: "ipv4", Kind: "rejected"}

	for _, text := range []string{"", "\n", bgpRoutesIntro, bgpRoutesIntro + bgpRoutesHeader} {
		fake.ShowOutputs[key] = text
		if got, err := c.ShowBGPNeighborRoutes(context.Background(), query); err != nil || got.Routes == nil || len(got.Routes) != 0 || got.NotKept {
			t.Errorf("%q = %+v, %v, want an empty list", text, got, err)
		}
	}
	for _, text := range []string{
		"bgpd is not running\n",
		bgpRoutesHeader + " *> 203.0.113.0/24\n",
		bgpRoutesHeader + " *> 203.0.113.0/24   192.0.2.2\n",
		bgpRoutesHeader + " *> 203.0.113.0/24   192.0.2.2                x             0 65002 i\n",
		bgpRoutesHeader + " *> nonsense         192.0.2.2                0             0 65002 i\n",
		bgpRoutesHeader + " *>\n",
	} {
		fake.ShowOutputs[key] = text
		if got, err := c.ShowBGPNeighborRoutes(context.Background(), query); err == nil {
			t.Errorf("%q = %+v, want an error", text, got)
		}
	}

	// VyOS can answer with a success or a failure.
	answer := func(text string, fails bool) (vyos.BGPRoutes, error) {
		delete(fake.ShowErrors, key)
		fake.ShowOutputs[key] = text
		if fails {
			fake.ShowErrors[key] = text
		}
		return c.ShowBGPNeighborRoutes(context.Background(), query)
	}
	for _, fails := range []bool{false, true} {
		if got, err := answer("% Inbound soft reconfiguration not enabled\n", fails); err != nil || !got.NotKept {
			t.Errorf("not kept = %+v, %v", got, err)
		}
		for _, text := range []string{"% No such neighbor or address family\n", "No such neighbor in this view/vrf\n", "View/Vrf red is unknown\n"} {
			if _, err := answer(text, fails); !errors.Is(err, vyos.ErrNoSuchBGPNeighbor) {
				t.Errorf("%q = %v", text, err)
			}
		}
	}
	if _, err := answer("something else", true); err == nil || errors.Is(err, vyos.ErrNoSuchBGPNeighbor) || !strings.Contains(err.Error(), "something else") {
		t.Errorf("other failure = %v", err)
	}
}

func TestBGPRoutesQuery_Valid(t *testing.T) {
	valid := vyos.BGPRoutesQuery{VRF: "red", Neighbor: "2001:db8::1", Family: "ipv6", Kind: "advertised"}
	if !valid.Valid() {
		t.Error("a valid query is rejected")
	}
	for name, change := range map[string]func(*vyos.BGPRoutesQuery){
		"vrf":        func(q *vyos.BGPRoutesQuery) { q.VRF = "a b" },
		"family":     func(q *vyos.BGPRoutesQuery) { q.Family = "l2vpn" },
		"kind":       func(q *vyos.BGPRoutesQuery) { q.Kind = "advertised-routes" },
		"neighbor":   func(q *vyos.BGPRoutesQuery) { q.Neighbor = "192.0.2.1;reboot" },
		"no address": func(q *vyos.BGPRoutesQuery) { q.Neighbor = "" },
		"zone":       func(q *vyos.BGPRoutesQuery) { q.Neighbor = "fe80::1%$(reboot)" },
	} {
		query := valid
		change(&query)
		if query.Valid() {
			t.Errorf("%s: %+v is accepted", name, query)
		}
	}
}
