package main

import (
	"strings"

	"github.com/walnuss0815/vyos-client/backend/internal/testutil"
)

// seedRoutingNeighbors populates the live state of the BGP, OSPF and OSPFv3
// neighbors. Only 192.168.2.20 is down, so that the Dashboard doesn't have too
// many hints. 192.168.30.40 connected from a listen range.
func seedRoutingNeighbors(fake *testutil.FakeVyOS) {
	type object = map[string]any
	setShowOutputJSON(fake, "bgp neighbors json", object{
		"203.0.113.1": object{
			"remoteAs": 64501, "bgpState": "Established", "bgpTimerUpString": "03w2d05h", "lastResetDueTo": "Waiting for peer OPEN",
			"addressFamilyInfo": object{"ipv4Unicast": object{"acceptedPrefixCounter": 948213, "sentPrefixCounter": 2}},
		},
		"192.168.2.20": object{
			"remoteAs": 64510, "bgpState": "Active", "lastResetDueTo": "BGP Notification send",
			"addressFamilyInfo": object{
				"ipv4Unicast": object{"acceptedPrefixCounter": 0},
				"ipv6Unicast": object{"acceptedPrefixCounter": 0},
			},
		},
		"192.168.2.21": object{
			"remoteAs": 64510, "bgpState": "Idle", "adminShutDown": true, "lastResetDueTo": "Admin. shutdown",
			"addressFamilyInfo": object{},
		},
		"eth4": object{
			"remoteAs": 64520, "bgpState": "Established", "bgpTimerUpString": "03w2d05h", "lastResetDueTo": "Waiting for peer OPEN",
			"addressFamilyInfo": object{"ipv6Unicast": object{"acceptedPrefixCounter": 1, "sentPrefixCounter": 4}},
		},
		"192.168.30.40": object{
			"remoteAs": 64510, "bgpState": "Established", "bgpTimerUpString": "1d02h33m",
			"addressFamilyInfo": object{
				"ipv4Unicast": object{"acceptedPrefixCounter": 3, "sentPrefixCounter": 14},
				"ipv6Unicast": object{"acceptedPrefixCounter": 1, "sentPrefixCounter": 1},
			},
		},
	})
	setShowOutputJSON(fake, "bgp vrf cameras neighbors json", object{
		"192.168.50.2": object{
			"remoteAs": 64530, "bgpState": "Established", "bgpTimerUpString": "2d04h11m",
			"addressFamilyInfo": object{"ipv4Unicast": object{"acceptedPrefixCounter": 1, "sentPrefixCounter": 1}},
		},
	})
	seedBGPRoutes(fake)
	setShowOutputJSON(fake, "ip ospf neighbor json", object{"neighbors": object{
		"192.168.2.2": []object{{"nbrState": "Full/DR", "upTimeInMsec": 2005965000, "ifaceName": "bond0:192.168.2.1"}},
		"192.168.2.3": []object{{"nbrState": "Full/Backup", "upTimeInMsec": 2005921000, "ifaceName": "bond0:192.168.2.1"}},
		"192.168.2.4": []object{{"nbrState": "2-Way/DROther", "upTimeInMsec": 95584000, "ifaceName": "bond0:192.168.2.1"}},
		"192.168.3.9": []object{{"nbrState": "Full/-", "upTimeInMsec": 754000, "ifaceName": "br0:192.168.3.1"}},
	}})
	fake.ShowOutputs["ipv6 ospfv3 neighbor"] = "Neighbor ID     Pri    DeadTime    State/IfState         Duration I/F[State]\n" +
		"192.168.30.2      1    00:00:33     Full/DR           23d05:12:45 bond0.30[DROther]\n" +
		"192.168.30.3      1    00:00:38     Full/BDR          23d05:12:41 bond0.30[DROther]\n" +
		"192.168.30.4      1    00:00:36   Twoway/DROther       1d02:33:04 bond0.30[DROther]\n" +
		"192.168.30.5      1    00:00:31     Full/DROther         00:04:19 bond0.30[DROther]\n"
}

// seedBGPRoutes populates the routes of some BGP neighbors, as FRR writes them.
func seedBGPRoutes(fake *testutil.FakeVyOS) {
	const (
		header  = "     Network          Next Hop            Metric LocPrf Weight Path\n"
		notKept = "% Inbound soft reconfiguration not enabled\n"
	)
	for neighbor, routes := range map[string]string{
		"ipv4 neighbors 203.0.113.1 advertised-routes": " *>  198.51.100.0/24  0.0.0.0                  0         32768 i\n" +
			" *>  203.0.113.0/24   0.0.0.0                  0         32768 i\n",
		"ipv4 neighbors 192.168.30.40 advertised-routes": "Originating default network 0.0.0.0/0\n\n" + header +
			" *>  192.168.0.0/16   0.0.0.0                            32768 i\n" +
			" *>  198.51.100.0/24  0.0.0.0                  0         32768 i\n" +
			" *>  203.0.113.0/24   0.0.0.0                  0         32768 i\n",
		"ipv4 neighbors 192.168.30.40 routes": " *>  192.168.130.0/24 192.168.30.40            0             0 64510 i\n" +
			" *>  192.168.131.0/24 192.168.30.40            0             0 64510 i\n" +
			" *   192.168.132.0/24 192.168.30.40           20             0 64510 64511 ?\n",
		"ipv6 neighbors 192.168.30.40 advertised-routes": " *>  2001:db8:50::/48 ::                       0         32768 i\n",
		"ipv6 neighbors 192.168.30.40 routes": " *>  2001:db8:130::/48\n" +
			"                    fe80::1ff:fe23:4567:890a\n" +
			"                                               0             0 64510 i\n",
		"ipv6 neighbors eth4 routes":                                " *>  2001:db8:4::/48 eth4                     0             0 64520 i\n",
		"vrf cameras ipv4 neighbors 192.168.50.2 advertised-routes": " *>  192.168.50.0/24  0.0.0.0                  0         32768 i\n",
		"vrf cameras ipv4 neighbors 192.168.50.2 routes":            " *>  192.168.51.0/24  192.168.50.2             0             0 64530 i\n",
	} {
		if !strings.Contains(routes, header) {
			routes = header + routes
		}
		fake.ShowOutputs["bgp "+neighbor] = routes
	}
	for _, neighbor := range []string{"ipv4 neighbors 192.168.30.40", "ipv6 neighbors 192.168.30.40", "ipv6 neighbors eth4", "vrf cameras ipv4 neighbors 192.168.50.2"} {
		fake.ShowOutputs["bgp "+neighbor+" received-routes"] = notKept
		fake.ShowOutputs["bgp "+neighbor+" filtered-routes"] = notKept
	}
}
