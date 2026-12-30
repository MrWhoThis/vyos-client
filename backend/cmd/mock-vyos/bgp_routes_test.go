package main

import (
	"context"
	"strings"
	"testing"

	"github.com/walnuss0815/vyos-client/backend/internal/testutil"
	"github.com/walnuss0815/vyos-client/backend/internal/vyos"
)

func TestSeedBGPRoutes(t *testing.T) {
	fake := testutil.New("key")
	defer fake.Close()
	seedBGPRoutes(fake)
	c, err := vyos.New(vyos.Config{BaseURL: fake.URL(), APIKey: "key"})
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]string{"advertised-routes": "advertised", "routes": "accepted", "received-routes": "received", "filtered-routes": "rejected"}
	for key := range fake.ShowOutputs {
		words := strings.Fields(strings.TrimPrefix(key, "bgp "))
		query := vyos.BGPRoutesQuery{}
		if words[0] == "vrf" {
			query.VRF, words = words[1], words[2:]
		}
		query.Family, query.Neighbor, query.Kind = words[0], words[2], kinds[words[3]]
		got, err := c.ShowBGPNeighborRoutes(context.Background(), query)
		if err != nil || got.NotKept == (len(got.Routes) > 0) {
			t.Errorf("%s = %+v, %v", key, got, err)
		}
		if want := key == "bgp ipv4 neighbors 192.168.30.40 advertised-routes"; got.SendsDefault != want {
			t.Errorf("%s: SendsDefault = %t", key, got.SendsDefault)
		}
	}
}
