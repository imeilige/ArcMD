package mermaid

import (
	"cmp"
	"math"
	"slices"
)

// A child box or layout item in its parent's coordinate system. Only the
// cross coordinate may move: edge routing relies on the global rank channels.
type flowBox struct {
	x, y, w, h float32
	shift      float32
}

func (b flowBox) axes(horizontal bool) (primary, primarySize, cross, crossSize float32) {
	if horizontal {
		return b.x, b.w, b.y, b.h
	}
	return b.y, b.h, b.x, b.w
}

// Reserve space for complete sibling rectangles before routing their edges.
// Different ranks can contain different numbers of descendants, so a gap
// between adjacent nodes in one rank cannot separate the enclosing boxes.
func packFlowSubgraphs(items []*flowLayoutItem, groups []*flowSubgraph, horizontal bool) {
	// The root has subgraph index -1. Offset indices by one to include it.
	children := make([][]*flowBox, len(groups)+1)
	for _, it := range items {
		parent := it.subgraph + 1
		children[parent] = append(children[parent], &it.flowBox)
	}
	hasGroup := make([]bool, len(children))
	for i := len(groups) - 1; i >= 0; i-- {
		members := children[i+1]
		if len(members) == 0 {
			continue
		}
		if hasGroup[i+1] {
			separateFlowBoxes(members, horizontal)
		}
		sg := groups[i]
		first := members[0]
		left, top, right, bottom := first.x, first.y, first.x+first.w, first.y+first.h
		for _, b := range members[1:] {
			left, top = min(left, b.x), min(top, b.y)
			right, bottom = max(right, b.x+b.w), max(bottom, b.y+b.h)
		}
		const pad = 16
		sg.flowBox = flowBox{x: left - pad, y: top - sg.topPad, w: max(right-left, sg.titleW) + 2*pad, h: bottom - top + sg.topPad + pad}
		parent := sg.parent + 1
		children[parent] = append(children[parent], &sg.flowBox)
		hasGroup[parent] = true
	}
	if hasGroup[0] {
		separateFlowBoxes(children[0], horizontal)
	}
	// Propagate each frame's total displacement to its descendants once.
	for _, sg := range groups {
		if sg.parent >= 0 {
			sg.move(groups[sg.parent].shift, horizontal)
		}
	}
	for _, it := range items {
		if it.subgraph >= 0 {
			it.move(groups[it.subgraph].shift, horizontal)
		}
		it.crossPos += it.shift
	}
}

func (b *flowBox) move(delta float32, horizontal bool) {
	b.shift += delta
	if horizontal {
		b.y += delta
	} else {
		b.x += delta
	}
}

func separateFlowBoxes(boxes []*flowBox, horizontal bool) {
	if len(boxes) < 2 {
		return
	}
	slices.SortStableFunc(boxes, func(a, b *flowBox) int {
		_, _, ac, as := a.axes(horizontal)
		_, _, bc, bs := b.axes(horizontal)
		return cmp.Compare(ac+as/2, bc+bs/2)
	})
	// Partition the primary axis at box boundaries. In each interval only
	// the furthest occupied edge constrains the next box in cross order.
	var stops []float32
	for _, box := range boxes {
		p, size, _, _ := box.axes(horizontal)
		stops = append(stops, p, p+size)
	}
	slices.Sort(stops)
	stops = slices.Compact(stops)
	type span struct {
		begin, end  int
		cross, size float32
	}
	spans := make([]span, len(boxes))
	for i, box := range boxes {
		p, size, cross, crossSize := box.axes(horizontal)
		begin, _ := slices.BinarySearch(stops, p)
		end, _ := slices.BinarySearch(stops, p+size)
		spans[i] = span{begin, end, cross, crossSize}
	}

	// Averaging the two feasible placements shares the displacement
	// between neighbours and preserves every separation constraint.
	shift := make([]float32, len(boxes))
	pack := func(reverse bool) {
		limits := make([]float32, len(stops)-1)
		for i := range limits {
			limits[i] = -math.MaxFloat32
		}
		for j := range boxes {
			i := j
			if reverse {
				i = len(boxes) - 1 - j
			}
			s := spans[i]
			start := s.cross
			if reverse {
				start = -start - s.size
			}
			pos := start
			occupied := limits[s.begin:s.end]
			for _, limit := range occupied {
				pos = max(pos, limit)
			}
			const frameGap = 12
			for k := range occupied {
				occupied[k] = pos + s.size + frameGap
			}
			delta := (pos - start) / 2
			if reverse {
				delta = -delta
			}
			shift[i] += delta
		}
	}
	pack(false)
	pack(true)
	for i, box := range boxes {
		box.move(shift[i], horizontal)
	}
}
