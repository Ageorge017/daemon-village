// Package graph knows who depends on whom, so that trouble can be traced to
// its first cause.
package graph

import (
	"slices"
	"strings"

	"daemon-village/internal/model"
)

// Needs returns what village.json says that a container cannot work without.
type Needs func(h model.HostObservation, name string) []string

// node is a container and its links, as positions in the list of all.
type node struct {
	v     *model.Villager
	host  string
	needs []int // cannot work without them
	near  []int // needs, or starts after
	links []int // near, or has worked with, in either direction
	stale bool
}

// Connect fills in the links between villagers, and marks those who wait for
// someone else as blocked. met lists pairs that worked together, each as
// "host ID/name"; those are friends, not a reason to wait. It returns the names
// in needs that fit nobody.
func Connect(villages []model.Village, hosts []model.HostObservation, needs Needs, met [][2]string) (unknown []string) {
	var all []node
	for i := range villages {
		v := &villages[i]
		for j := range v.Villagers {
			all = append(all, node{v: &v.Villagers[j], host: v.HostID, stale: v.Stale})
		}
	}
	find := func(fits func(node) bool) int { return slices.IndexFunc(all, fits) }
	link := func(list *[]int, to int) {
		if !slices.Contains(*list, to) {
			*list = append(*list, to)
		}
	}
	for _, h := range hosts {
		for _, o := range h.Containers {
			me := find(func(n node) bool { return n.v.ID == h.ID+"/"+o.ID })
			if me < 0 {
				continue
			}
			on := func(to int) {
				if to >= 0 && to != me {
					link(&all[me].needs, to)
					link(&all[me].near, to)
				}
			}
			if o.NetworkOf != "" {
				if i := slices.IndexFunc(h.Containers, func(x model.Observation) bool { return is(x, o.NetworkOf) }); i >= 0 {
					id := h.ID + "/" + h.Containers[i].ID
					on(find(func(n node) bool { return n.v.ID == id }))
				}
			}
			for _, x := range h.Containers {
				if o.Project == "" || x.Project != o.Project || !slices.Contains(o.StartsAfter, x.Service) {
					continue
				}
				if to := find(func(n node) bool { return n.v.ID == h.ID+"/"+x.ID }); to >= 0 && to != me {
					link(&all[me].near, to)
				}
			}
		}
	}
	for _, h := range hosts {
		for me := range all {
			if all[me].host != h.ID {
				continue
			}
			for _, want := range needs(h, all[me].v.Name) {
				to := find(func(n node) bool { return n.host == h.ID && n.v.Name == want })
				if system, name, ok := strings.Cut(want, "/"); ok {
					to = find(func(n node) bool {
						return n.v.Name == name && slices.ContainsFunc(hosts, func(x model.HostObservation) bool { return x.ID == n.host && (x.Name == system || x.ID == system) })
					})
				}
				if to < 0 {
					unknown = append(unknown, want)
				} else if to != me {
					link(&all[me].needs, to)
					link(&all[me].near, to)
				}
			}
		}
	}
	for i := range all {
		for _, to := range all[i].near {
			link(&all[i].links, to)
			link(&all[to].links, i)
		}
	}
	for _, pair := range met {
		a := find(func(n node) bool { return n.host+"/"+n.v.Name == pair[0] })
		b := find(func(n node) bool { return n.host+"/"+n.v.Name == pair[1] })
		if a >= 0 && b >= 0 && a != b {
			link(&all[a].links, b)
			link(&all[b].links, a)
		}
	}
	for i := range all {
		all[i].v.Links, all[i].v.Near = []string{}, nil
		for _, to := range all[i].links {
			all[i].v.Links = append(all[i].v.Links, all[to].v.ID)
			if slices.Contains(all[i].near, to) || slices.Contains(all[to].near, i) {
				all[i].v.Near = append(all[i].v.Near, all[to].v.ID)
			}
		}
	}
	block(all)
	slices.Sort(unknown)
	return slices.Compact(unknown)
}

// is matches Docker's reference to a container: its name, or an ID of which
// some sources only know the beginning.
func is(o model.Observation, ref string) bool {
	return o.Name == ref || o.ID == ref ||
		len(o.ID) >= 12 && len(ref) >= 12 && (strings.HasPrefix(ref, o.ID) || strings.HasPrefix(o.ID, ref))
}

// block finds the first cause for everyone who waits.
func block(all []node) {
	reach := make([][]bool, len(all)) // whom one needs, directly or not
	for i := range all {
		reach[i] = make([]bool, len(all))
		queue := slices.Clone(all[i].needs)
		for len(queue) > 0 {
			to := queue[0]
			queue = queue[1:]
			if !reach[i][to] {
				reach[i][to] = true
				queue = append(queue, all[to].needs...)
			}
		}
	}
	down := make([]bool, len(all))
	for i, n := range all {
		switch n.v.State {
		case model.StateAsleep, model.StateSick, model.StateDizzy, model.StateFainting:
			down[i] = !n.stale // old news blames nobody
		}
	}
	// A first cause is down, and needs nobody who is. Of several that need each
	// other, one has to be it, or the trouble would vanish.
	first := func(i int) bool {
		for z := range all {
			if z != i && down[z] && reach[i][z] && (!reach[z][i] || z < i) {
				return false
			}
		}
		return down[i]
	}
	type wait struct{ who, cause int }
	var waits []wait
	for i, n := range all {
		if n.stale || n.v.State == model.StateAsleep || first(i) {
			continue
		}
		for c := range all {
			if c != i && reach[i][c] && first(c) {
				waits = append(waits, wait{i, c})
				break
			}
		}
	}
	reasons := make([]string, len(all))
	for i := range all {
		reasons[i] = all[i].v.Reason
	}
	for _, w := range waits {
		v, cause := all[w.who].v, all[w.cause].v
		v.State, v.BlockedBy = model.StateBlocked, cause.ID
		v.Reason = "Waiting for " + cause.Name + ": " + reasons[w.cause]
		v.Conditions = append([]model.State{model.StateBlocked}, v.Conditions...)
	}
}
