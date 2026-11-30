// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// TestCountDistinct: a definition reached from two resources counts once;
// an embedded child collection never owns; siblings and values count per
// use.
func TestCountDistinct(t *testing.T) {
	vnet := identAnchor{"n/vnet.json:VirtualNetwork", ""}
	sub := func(base string) identAnchor { return identAnchor{"n/vnet.json:Subnet", base} }
	ref := func(base string) identAnchor { return identAnchor{"n/types.json:SubResource", base} }
	key := func(base string) identAnchor { return identAnchor{"n/disk.json:Key", base} }
	row := func(res, body string, attrs ...*Attr) *ResRow {
		r := &ResRow{Service: "Network", Resource: res, body: body}
		for i, a := range attrs {
			by := None
			if res == "Network/virtualNetworks" && i == 0 {
				by = Official
			}
			r.Attrs = append(r.Attrs, &AttrRow{Service: "Network", Resource: res, Attribute: a.Path, By: by, attr: a})
		}
		return r
	}
	at := func(p string, items []string, as ...identAnchor) *Attr {
		return &Attr{Path: p, Items: items, Anchors: as}
	}
	sitems := []string{"n/vnet.json:Subnet"}
	v := row("Network/virtualNetworks", "n/vnet.json:VirtualNetwork",
		at("properties.subnets[].a", sitems, vnet, sub("properties.subnets[]")),
		at("properties.subnets[].b", sitems, vnet, sub("properties.subnets[]")),
		at("properties.subnets[].c", sitems, vnet, sub("properties.subnets[]")),
		at("properties.subnets[].d", sitems, vnet, sub("properties.subnets[]")),
		// SubResource {id} twice: a value
		at("properties.x.id", nil, vnet, ref("properties.x")),
		at("properties.y.id", nil, vnet, ref("properties.y")),
		// Key (4 leaves) for two fields of the parent: siblings
		at("k1.a", nil, vnet, key("k1")), at("k1.b", nil, vnet, key("k1")), at("k1.c", nil, vnet, key("k1")), at("k1.d", nil, vnet, key("k1")),
		at("k2.a", nil, vnet, key("k2")), at("k2.b", nil, vnet, key("k2")), at("k2.c", nil, vnet, key("k2")), at("k2.d", nil, vnet, key("k2")),
	)
	s := row("Network/virtualNetworks/subnets", "n/vnet.json:Subnet",
		at("a", nil, sub("")), at("b", nil, sub("")), at("c", nil, sub("")), at("d", nil, sub("")),
	)
	countDistinct([]*ResRow{v, s})
	if got := v.Attrs[0].Ident; got != "n/vnet.json:Subnet.a" {
		t.Errorf("subnets[].a ident = %q", got)
	}
	if got := v.Attrs[4].Ident; got != "n/vnet.json:VirtualNetwork.properties.x.id" {
		t.Errorf("value ident = %q", got)
	}
	if got := v.Attrs[6].Ident; got != "n/vnet.json:VirtualNetwork.k1.a" {
		t.Errorf("sibling ident = %q", got)
	}
	// The virtual network: 2 references + 8 sibling leaves; subnets[] owns nothing.
	if v.DTotal != 10 || v.DOfficial != 0 {
		t.Errorf("virtual network distinct %d (official %d), want 10 (0)", v.DTotal, v.DOfficial)
	}
	// The subnet owns a-d, and a is official through the parent's path.
	if s.DTotal != 4 || s.DOfficial != 1 {
		t.Errorf("subnet distinct %d (official %d), want 4 (1)", s.DTotal, s.DOfficial)
	}
	if !s.Attrs[0].Counted || v.Attrs[0].Counted {
		t.Errorf("the subnet's row should be the counted one")
	}
}
