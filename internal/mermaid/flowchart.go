package mermaid

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

type flowDir uint8

const (
	dirTD flowDir = iota
	dirBT
	dirLR
	dirRL
)

type flowNode struct {
	id       string
	label    string
	shape    ShapeKind
	subgraph int // -1 if top-level
	rank     int
	order    int
	x, y     float32
	w, h     float32
	labelW   float32
	labelH   float32
}

type flowEdge struct {
	from       int
	to         int
	label      string
	style      EdgeKind
	startM     MarkerKind
	endM       MarkerKind
	reversed   bool
	labelW     float32
	labelH     float32
	dummies    []int // indices into layout items in original edge direction (from -> to)
	labelDummy int   // index into layout items, or -1
}

type flowSubgraph struct {
	id     string
	title  string
	parent int
	nodes  []int
	depth  int
	titleW float32
	titleH float32
	topPad float32
	x, y   float32
	w, h   float32
}

type flowLayoutItem struct {
	node      *flowNode
	subgraph  int
	dummyEdge int
	isLabel   bool
	rank      int
	order     int
	x, y      float32
	w, h      float32
	leftHalf  float32
	rightHalf float32
	crossPos  float32
}

func layoutFlowchart(lines []string, measure MeasureFunc) (Diagram, error) {
	fields := strings.Fields(lines[0])
	dir := dirTD
	if len(fields) >= 2 {
		switch strings.ToUpper(fields[1]) {
		case "LR":
			dir = dirLR
		case "RL":
			dir = dirRL
		case "BT":
			dir = dirBT
		case "TD", "TB":
			dir = dirTD
		}
	}

	var (
		nodes     []*flowNode
		nodeMap   = map[string]int{}
		edges     []flowEdge
		subgraphs []*flowSubgraph
		sgStack   []int
	)

	ensureNode := func(id, label string, shape ShapeKind, explicit bool) int {
		if idx, ok := nodeMap[id]; ok {
			n := nodes[idx]
			if explicit {
				n.label = label
				n.shape = shape
			}
			if n.subgraph < 0 && len(sgStack) > 0 {
				sg := sgStack[len(sgStack)-1]
				n.subgraph = sg
				subgraphs[sg].nodes = append(subgraphs[sg].nodes, idx)
			}
			return idx
		}
		sg := -1
		if len(sgStack) > 0 {
			sg = sgStack[len(sgStack)-1]
		}
		if label == "" {
			label = id
		}
		idx := len(nodes)
		nodes = append(nodes, &flowNode{
			id:       id,
			label:    label,
			shape:    shape,
			subgraph: sg,
		})
		nodeMap[id] = idx
		if sg >= 0 {
			subgraphs[sg].nodes = append(subgraphs[sg].nodes, idx)
		}
		return idx
	}

	for _, raw := range lines[1:] {
		low := strings.ToLower(raw)
		switch {
		case strings.HasPrefix(low, "subgraph ") || low == "subgraph":
			id, title := parseSubgraphHeader(strings.TrimSpace(raw[len("subgraph"):]), len(subgraphs))
			parent := -1
			depth := 0
			if len(sgStack) > 0 {
				parent = sgStack[len(sgStack)-1]
				depth = subgraphs[parent].depth + 1
			}
			sgIdx := len(subgraphs)
			subgraphs = append(subgraphs, &flowSubgraph{id: id, title: title, parent: parent, depth: depth})
			sgStack = append(sgStack, sgIdx)
			continue
		case low == "end":
			if len(sgStack) > 0 {
				sgStack = sgStack[:len(sgStack)-1]
			}
			continue
		case strings.HasPrefix(low, "direction ") ||
			strings.HasPrefix(low, "classdef ") ||
			strings.HasPrefix(low, "class ") ||
			strings.HasPrefix(low, "style ") ||
			strings.HasPrefix(low, "linkstyle ") ||
			strings.HasPrefix(low, "click "):
			continue
		}

		// Parse chained nodes & edges on this line (e.g. "A[Start] --> B & C").
		segs, ops := splitFlowChain(raw)
		if len(segs) == 0 {
			continue
		}
		var prevGroup []int
		for si, seg := range segs {
			parts := splitAmpersand(seg)
			var curGroup []int
			for _, part := range parts {
				id, label, shape, explicit, ok := parseFlowNodeExpr(part)
				if !ok {
					continue
				}
				curGroup = append(curGroup, ensureNode(id, label, shape, explicit))
			}
			if si > 0 && si-1 < len(ops) {
				op := ops[si-1]
				for _, u := range prevGroup {
					for _, v := range curGroup {
						edges = append(edges, flowEdge{
							from:       u,
							to:         v,
							label:      op.label,
							style:      op.style,
							startM:     op.startM,
							endM:       op.endM,
							labelDummy: -1,
						})
					}
				}
			}
			prevGroup = curGroup
		}
	}

	if len(nodes) == 0 {
		return Diagram{}, fmt.Errorf("flowchart has no nodes")
	}

	// Measure nodes & edge labels.
	const (
		nodeFontSize float32 = 13
		edgeFontSize float32 = 11.5
		sgFontSize   float32 = 12
	)
	for _, n := range nodes {
		lw, lh := measure(n.label, nodeFontSize, false)
		n.labelW, n.labelH = lw, lh
		padX := float32(28)
		padY := float32(18)
		switch n.shape {
		case ShapeDiamond:
			padX, padY = lw*0.5+28, lh*0.6+24
		case ShapeHexagon:
			padX, padY = 40, 20
		case ShapeCircle:
			side := max(lw+22, lh+22)
			n.w, n.h = max(40, side), max(40, side)
			continue
		case ShapeCylinder:
			padX, padY = 28, 28
		case ShapeParallelogram:
			padX, padY = 36, 18
		case ShapeStadium:
			padX, padY = 32, 18
		case ShapeSubroutine:
			padX, padY = 36, 18
		}
		n.w = max(56, lw+padX)
		n.h = max(34, lh+padY)
	}
	for i := range edges {
		if edges[i].label != "" {
			lw, lh := measure(edges[i].label, edgeFontSize, false)
			edges[i].labelW, edges[i].labelH = lw+12, lh+6
		}
	}
	for _, sg := range subgraphs {
		tw, th := measure(sg.title, sgFontSize, true)
		sg.titleW, sg.titleH = tw, th
		sg.topPad = max(26, th+12)
	}

	// Cycle removal via DFS so rank assignment always terminates on cyclic graphs.
	adj := make([][]int, len(nodes))
	for i, e := range edges {
		if e.from != e.to {
			adj[e.from] = append(adj[e.from], i)
		}
	}
	visited := make([]uint8, len(nodes)) // 0=unvisited, 1=visiting, 2=done
	var dfs func(int)
	dfs = func(u int) {
		visited[u] = 1
		for _, ei := range adj[u] {
			v := edges[ei].to
			if visited[v] == 1 {
				edges[ei].reversed = true
			} else if visited[v] == 0 {
				dfs(v)
			}
		}
		visited[u] = 2
	}
	for u := range nodes {
		if visited[u] == 0 {
			dfs(u)
		}
	}

	// Longest-path rank assignment on DAG + reverse-topological tightening.
	nCount := len(nodes)
	dagOut := make([][]int, nCount)
	dagIn := make([]int, nCount)
	dagInDeg := make([]int, nCount)
	for _, e := range edges {
		if e.from == e.to {
			continue
		}
		u, v := e.from, e.to
		if e.reversed {
			u, v = v, u
		}
		dagOut[u] = append(dagOut[u], v)
		dagIn[v]++
		dagInDeg[v]++
	}
	var q []int
	for u := range nodes {
		if dagIn[u] == 0 {
			q = append(q, u)
		}
	}
	var topo []int
	maxRank := 0
	for len(q) > 0 {
		u := q[0]
		q = q[1:]
		topo = append(topo, u)
		for _, v := range dagOut[u] {
			if nodes[v].rank < nodes[u].rank+1 {
				nodes[v].rank = nodes[u].rank + 1
				maxRank = max(maxRank, nodes[v].rank)
			}
			dagIn[v]--
			if dagIn[v] == 0 {
				q = append(q, v)
			}
		}
	}
	for ti := len(topo) - 1; ti >= 0; ti-- {
		u := topo[ti]
		if len(dagOut[u]) == 0 || len(dagOut[u]) < dagInDeg[u] {
			continue
		}
		minSucc := maxRank
		for _, v := range dagOut[u] {
			minSucc = min(minSucc, nodes[v].rank)
		}
		if minSucc-1 > nodes[u].rank {
			nodes[u].rank = minSucc - 1
		}
	}

	// Coordinate setup & virtual dummy waypoints for multi-rank forward edges.
	horizontal := dir == dirLR || dir == dirRL
	reversedAxis := dir == dirBT || dir == dirRL
	const (
		rankGapBaseH float32 = 52
		rankGapBaseV float32 = 46
		crossGap     float32 = 28
		sgGapExtra   float32 = 24
		outerPad     float32 = 16
	)

	items := make([]*flowLayoutItem, nCount)
	for i, n := range nodes {
		items[i] = &flowLayoutItem{
			node:      n,
			subgraph:  n.subgraph,
			dummyEdge: -1,
			rank:      n.rank,
			w:         n.w,
			h:         n.h,
		}
	}

	var virtAdj [][2]int
	for ei := range edges {
		e := &edges[ei]
		if e.from == e.to || e.reversed {
			continue
		}
		rU, rV := items[e.from].rank, items[e.to].rank
		span := rV - rU
		if span <= 1 {
			if span == 1 {
				virtAdj = append(virtAdj, [2]int{e.from, e.to})
			}
			continue
		}
		sg := -1
		if nodes[e.from].subgraph >= 0 && nodes[e.from].subgraph == nodes[e.to].subgraph {
			sg = nodes[e.from].subgraph
		}
		labelRank := rU + span/2
		prev := e.from
		for r := rU + 1; r < rV; r++ {
			dw, dh := float32(16), float32(16)
			isLbl := false
			if r == labelRank && e.label != "" {
				dw, dh = e.labelW+8, e.labelH+4
				isLbl = true
			} else if horizontal && e.label != "" {
				dh = max(float32(16), min(e.labelH+4, 30))
			}
			dIdx := len(items)
			items = append(items, &flowLayoutItem{
				subgraph:  sg,
				dummyEdge: ei,
				isLabel:   isLbl,
				rank:      r,
				w:         dw,
				h:         dh,
			})
			e.dummies = append(e.dummies, dIdx)
			if isLbl {
				e.labelDummy = dIdx
			}
			virtAdj = append(virtAdj, [2]int{prev, dIdx})
			prev = dIdx
		}
		virtAdj = append(virtAdj, [2]int{prev, e.to})
	}

	ranks := make([][]int, maxRank+1)
	for i, it := range items {
		ranks[it.rank] = append(ranks[it.rank], i)
	}
	for r := range ranks {
		for ord, idx := range ranks[r] {
			items[idx].order = ord
		}
	}

	preds := make([][]int, len(items))
	succs := make([][]int, len(items))
	for _, pair := range virtAdj {
		u, v := pair[0], pair[1]
		succs[u] = append(succs[u], v)
		preds[v] = append(preds[v], u)
	}

	// Crossing reduction via alternating barycenter sweeps.
	for sweep := 0; sweep < 6; sweep++ {
		if sweep%2 == 0 {
			for r := 1; r <= maxRank; r++ {
				sortFlowRankByBarycenter(ranks[r], preds, items)
			}
		} else {
			for r := maxRank - 1; r >= 0; r-- {
				sortFlowRankByBarycenter(ranks[r], succs, items)
			}
		}
	}
	for _, n := range nodes {
		n.order = items[nodeMap[n.id]].order
	}

	// Primary-axis coordinates & inter-rank open channels.
	rankGap := make([]float32, maxRank+1)
	for r := 0; r < maxRank; r++ {
		if horizontal {
			rankGap[r] = rankGapBaseH
		} else {
			rankGap[r] = rankGapBaseV
		}
	}

	fwdOut := make([]int, nCount)
	fwdIn := make([]int, nCount)
	for _, e := range edges {
		if e.reversed || e.from == e.to {
			continue
		}
		fwdOut[e.from]++
		fwdIn[e.to]++
	}

	// Compute subgraph vertical clearances (for TD/BT) and edge label reservations.
	sgMinRank := make([]int, len(subgraphs))
	sgMaxRank := make([]int, len(subgraphs))
	for i := range subgraphs {
		sgMinRank[i] = maxRank + 1
		sgMaxRank[i] = -1
	}
	for _, n := range nodes {
		for si := n.subgraph; si >= 0; si = subgraphs[si].parent {
			sgMinRank[si] = min(sgMinRank[si], n.rank)
			sgMaxRank[si] = max(sgMaxRank[si], n.rank)
		}
	}
	// Cumulative top header height needed above the visual top rank of each subgraph.
	sgTopSpan := make([]float32, len(subgraphs))
	for i := range subgraphs {
		if sgMaxRank[i] < 0 {
			continue
		}
		sum := float32(0)
		for si := i; si >= 0; si = subgraphs[si].parent {
			sum += subgraphs[si].topPad
		}
		sgTopSpan[i] = sum
	}
	if !horizontal && len(subgraphs) > 0 {
		for si := range subgraphs {
			if sgMaxRank[si] < 0 {
				continue
			}
			if reversedAxis {
				r := sgMaxRank[si]
				if r >= 0 && r < maxRank {
					rankGap[r] = max(rankGap[r], sgTopSpan[si]+28)
				}
			} else {
				r := sgMinRank[si]
				if r > 0 && r <= maxRank {
					rankGap[r-1] = max(rankGap[r-1], sgTopSpan[si]+28)
				}
			}
		}
	}

	// Returns total subgraph top-header margin (if any) occupying the channel between rU and rU+1 for edge (u -> v).
	edgeSubgraphHeaderGap := func(u, v int) float32 {
		if horizontal || len(subgraphs) == 0 {
			return 0
		}
		var best float32
		if !reversedAxis {
			// TD: top border sits immediately above v when v enters a subgraph at its min rank.
			for si := nodes[v].subgraph; si >= 0; si = subgraphs[si].parent {
				if !nodeInSubgraph(nodes[u].subgraph, si, subgraphs) && sgMinRank[si] == nodes[v].rank {
					best = max(best, sgTopSpan[si])
				}
			}
		} else {
			// BT: top border sits immediately above u when u exits a subgraph at its max rank.
			for si := nodes[u].subgraph; si >= 0; si = subgraphs[si].parent {
				if !nodeInSubgraph(nodes[v].subgraph, si, subgraphs) && sgMaxRank[si] == nodes[u].rank {
					best = max(best, sgTopSpan[si])
				}
			}
		}
		return best
	}

	labelHalf := make([]float32, len(items))
	for _, e := range edges {
		if e.label == "" || e.from == e.to || e.reversed {
			continue
		}
		rU, rV := items[e.from].rank, items[e.to].rank
		if rV == rU+1 {
			if horizontal {
				rankGap[rU] = max(rankGap[rU], e.labelW+44)
			} else {
				hdr := edgeSubgraphHeaderGap(e.from, e.to)
				rankGap[rU] = max(rankGap[rU], hdr+e.labelH+44)
			}
			owner := e.to
			if fwdOut[e.from] == 1 && fwdIn[e.to] > 1 {
				owner = e.from
			}
			span := e.labelW/2 + 4
			if horizontal {
				span = e.labelH/2 + 2
			}
			labelHalf[owner] = max(labelHalf[owner], span)
		}
	}

	rankThick := make([]float32, maxRank+1)
	rankCenter := make([]float32, maxRank+1)
	for r := 0; r <= maxRank; r++ {
		for _, ii := range ranks[r] {
			it := items[ii]
			thick := it.h
			if horizontal {
				thick = it.w
			}
			rankThick[r] = max(rankThick[r], thick)
		}
	}

	curPrimary := outerPad
	for r := 0; r <= maxRank; r++ {
		rankCenter[r] = curPrimary + rankThick[r]/2
		curPrimary += rankThick[r]
		if r < maxRank {
			curPrimary += rankGap[r]
		}
	}
	totalPrimary := curPrimary + outerPad
	if reversedAxis {
		for r := 0; r <= maxRank; r++ {
			rankCenter[r] = totalPrimary - rankCenter[r]
		}
	}

	dirSign := float32(1)
	if reversedAxis {
		dirSign = -1
	}
	chStart := make([]float32, maxRank+1)
	chEnd := make([]float32, maxRank+1)
	for r := 0; r < maxRank; r++ {
		chStart[r] = rankCenter[r] + dirSign*(rankThick[r]/2)
		chEnd[r] = rankCenter[r+1] - dirSign*(rankThick[r+1]/2)
	}

	// Cross-axis extents & PAV alignment relaxation.
	for i, it := range items {
		span := it.w
		if horizontal {
			span = it.h
		}
		half := max(span/2, labelHalf[i])
		it.leftHalf = half
		it.rightHalf = half
	}

	itemGap := func(prev, cur *flowLayoutItem) float32 {
		g := crossGap
		if prev.subgraph != cur.subgraph {
			g += sgGapExtra
			if horizontal && cur.subgraph >= 0 {
				g += max(0, subgraphs[cur.subgraph].topPad-16)
			}
		}
		return g
	}

	for r := 0; r <= maxRank; r++ {
		row := ranks[r]
		if len(row) == 0 {
			continue
		}
		var total float32
		for idxPos, ii := range row {
			if idxPos > 0 {
				total += itemGap(items[row[idxPos-1]], items[ii])
			}
			total += items[ii].leftHalf + items[ii].rightHalf
		}
		cur := -total / 2
		for idxPos, ii := range row {
			if idxPos > 0 {
				cur += itemGap(items[row[idxPos-1]], items[ii])
			}
			items[ii].crossPos = cur + items[ii].leftHalf
			cur += items[ii].leftHalf + items[ii].rightHalf
		}
	}

	for pass := 0; pass < 5; pass++ {
		if pass%2 == 0 {
			for r := 1; r <= maxRank; r++ {
				relaxFlowRankCross(ranks[r], preds, items, itemGap)
			}
		} else {
			for r := maxRank - 1; r >= 0; r-- {
				relaxFlowRankCross(ranks[r], succs, items, itemGap)
			}
		}
	}

	// Straighten multi-rank dummy corridors without violating sibling spacing.
	var multiDummyEdges []int
	for ei := range edges {
		if len(edges[ei].dummies) >= 2 {
			multiDummyEdges = append(multiDummyEdges, ei)
		}
	}
	slices.SortStableFunc(multiDummyEdges, func(a, b int) int {
		avgOrd := func(dummies []int) float64 {
			sum := 0.0
			for _, di := range dummies {
				sum += float64(items[di].order)
			}
			return sum / float64(len(dummies))
		}
		oa, ob := avgOrd(edges[a].dummies), avgOrd(edges[b].dummies)
		if oa > ob {
			return -1
		}
		if oa < ob {
			return 1
		}
		return a - b
	})
	for _, ei := range multiDummyEdges {
		dummies := edges[ei].dummies
		allLast := true
		allFirst := true
		maxLane := float32(-1e9)
		minLane := float32(1e9)
		sumLane := float32(0)
		globalLo := float32(-1e9)
		globalHi := float32(1e9)
		for _, di := range dummies {
			it := items[di]
			row := ranks[it.rank]
			if it.order != len(row)-1 {
				allLast = false
			}
			if it.order != 0 {
				allFirst = false
			}
			maxLane = max(maxLane, it.crossPos)
			minLane = min(minLane, it.crossPos)
			sumLane += it.crossPos
			if it.order > 0 {
				prev := items[row[it.order-1]]
				lo := prev.crossPos + prev.rightHalf + itemGap(prev, it) + it.leftHalf
				globalLo = max(globalLo, lo)
			}
			if it.order+1 < len(row) {
				next := items[row[it.order+1]]
				hi := next.crossPos - next.leftHalf - itemGap(it, next) - it.rightHalf
				globalHi = min(globalHi, hi)
			}
		}
		switch {
		case allLast:
			for _, di := range dummies {
				items[di].crossPos = maxLane
			}
		case allFirst:
			for _, di := range dummies {
				items[di].crossPos = minLane
			}
		case globalLo <= globalHi:
			target := sumLane / float32(len(dummies))
			if target < globalLo {
				target = globalLo
			}
			if target > globalHi {
				target = globalHi
			}
			for _, di := range dummies {
				items[di].crossPos = target
			}
		default:
			for _, di := range dummies {
				it := items[di]
				row := ranks[it.rank]
				pos := maxLane
				if it.order > 0 {
					prev := items[row[it.order-1]]
					pos = max(pos, prev.crossPos+prev.rightHalf+itemGap(prev, it)+it.leftHalf)
				}
				if it.order+1 < len(row) {
					next := items[row[it.order+1]]
					pos = min(pos, next.crossPos-next.leftHalf-itemGap(it, next)-it.rightHalf)
				}
				items[di].crossPos = pos
			}
		}
	}

	// Center single-node root/sink ranks over their adjacent neighbors.
	for r := 0; r <= maxRank; r++ {
		if len(ranks[r]) == 1 {
			ii := ranks[r][0]
			if len(preds[ii]) == 0 || len(succs[ii]) == 0 {
				var nbs []int
				nbs = append(nbs, preds[ii]...)
				nbs = append(nbs, succs[ii]...)
				if len(nbs) > 0 {
					var sum float32
					for _, nb := range nbs {
						sum += items[nb].crossPos
					}
					items[ii].crossPos = sum / float32(len(nbs))
				}
			}
		}
	}

	for _, it := range items {
		if horizontal {
			it.x = rankCenter[it.rank] - it.w/2
			it.y = it.crossPos - it.h/2
		} else {
			it.x = it.crossPos - it.w/2
			it.y = rankCenter[it.rank] - it.h/2
		}
		if it.node != nil {
			it.node.x = it.x
			it.node.y = it.y
		}
	}

	// Compute subgraph bounding boxes bottom-up (deepest first).
	var diag Diagram
	diag.Kind = "flowchart"

	if len(subgraphs) > 0 {
		sgOrder := make([]int, len(subgraphs))
		for i := range subgraphs {
			sgOrder[i] = i
		}
		slices.SortFunc(sgOrder, func(a, b int) int { return subgraphs[b].depth - subgraphs[a].depth })
		for _, si := range sgOrder {
			sg := subgraphs[si]
			minX, minY := float32(1e9), float32(1e9)
			maxX, maxY := float32(-1e9), float32(-1e9)
			hasAny := false
			for _, ni := range sg.nodes {
				n := nodes[ni]
				minX = min(minX, n.x)
				minY = min(minY, n.y)
				maxX = max(maxX, n.x+n.w)
				maxY = max(maxY, n.y+n.h)
				hasAny = true
			}
			for _, child := range subgraphs {
				if child.parent == si && child.w > 0 {
					minX = min(minX, child.x)
					minY = min(minY, child.y)
					maxX = max(maxX, child.x+child.w)
					maxY = max(maxY, child.y+child.h)
					hasAny = true
				}
			}
			if !hasAny {
				continue
			}
			pad := float32(16)
			sg.x = minX - pad
			sg.y = minY - sg.topPad
			sg.w = max(maxX-minX+2*pad, sg.titleW+2*pad)
			sg.h = maxY - minY + sg.topPad + pad
		}
		// Emit shallowest subgraphs first so nested boxes paint on top of outer ones.
		slices.SortFunc(sgOrder, func(a, b int) int { return subgraphs[a].depth - subgraphs[b].depth })
		for _, si := range sgOrder {
			sg := subgraphs[si]
			if sg.w <= 0 {
				continue
			}
			diag.Shapes = append(diag.Shapes, ShapeOp{
				Kind:   ShapeRound,
				Role:   RoleSubgraph,
				X:      sg.x,
				Y:      sg.y,
				W:      sg.w,
				H:      sg.h,
				Radius: 10,
			})
			diag.Labels = append(diag.Labels, LabelOp{
				Text:  sg.title,
				X:     sg.x + 12,
				Y:     sg.y + 8,
				W:     sg.titleW,
				H:     sg.titleH,
				Size:  sgFontSize,
				Bold:  true,
				Align: -1,
				Role:  RoleSubgraph,
			})
		}
	}

	// Port allocation for forward edges (sorted by opposite side cross position).
	outLists := make([][]int, nCount)
	inLists := make([][]int, nCount)
	for ei, e := range edges {
		if e.reversed || e.from == e.to {
			continue
		}
		outLists[e.from] = append(outLists[e.from], ei)
		inLists[e.to] = append(inLists[e.to], ei)
	}
	edgeTargetCross := func(ei int) float32 {
		e := edges[ei]
		if len(e.dummies) > 0 {
			return items[e.dummies[0]].crossPos
		}
		return items[e.to].crossPos
	}
	edgeSourceCross := func(ei int) float32 {
		e := edges[ei]
		if len(e.dummies) > 0 {
			return items[e.dummies[len(e.dummies)-1]].crossPos
		}
		return items[e.from].crossPos
	}

	startPort := make([][2]float32, len(edges))
	endPort := make([][2]float32, len(edges))
	outPortIdx := make([]int, len(edges))
	outPortTotal := make([]int, len(edges))
	inPortIdx := make([]int, len(edges))
	inPortTotal := make([]int, len(edges))

	for u := 0; u < nCount; u++ {
		list := outLists[u]
		slices.SortStableFunc(list, func(a, b int) int {
			ca, cb := edgeTargetCross(a), edgeTargetCross(b)
			if ca < cb {
				return -1
			}
			if ca > cb {
				return 1
			}
			return a - b
		})
		n := nodes[u]
		for k, ei := range list {
			outPortIdx[ei] = k
			outPortTotal[ei] = len(list)
			off := flowPortOffset(n, horizontal, k, len(list))
			startPort[ei] = flowPortPoint(n, horizontal, reversedAxis, true, off)
		}
	}
	for v := 0; v < nCount; v++ {
		list := inLists[v]
		slices.SortStableFunc(list, func(a, b int) int {
			ca, cb := edgeSourceCross(a), edgeSourceCross(b)
			if ca < cb {
				return -1
			}
			if ca > cb {
				return 1
			}
			return a - b
		})
		n := nodes[v]
		for k, ei := range list {
			inPortIdx[ei] = k
			inPortTotal[ei] = len(list)
			off := flowPortOffset(n, horizontal, k, len(list))
			endPort[ei] = flowPortPoint(n, horizontal, reversedAxis, false, off)
		}
	}

	// Precompute outer corridor bounds per rank for back-edge detours.
	rankMinCross := make([]float32, maxRank+1)
	rankMaxCross := make([]float32, maxRank+1)
	for r := 0; r <= maxRank; r++ {
		minC, maxC := float32(1e9), float32(-1e9)
		for _, ii := range ranks[r] {
			it := items[ii]
			if horizontal {
				minC = min(minC, it.y)
				maxC = max(maxC, it.y+it.h)
			} else {
				minC = min(minC, it.x)
				maxC = max(maxC, it.x+it.w)
			}
		}
		for _, sg := range subgraphs {
			if sg.w <= 0 {
				continue
			}
			var rMinP, rMaxP float32
			if horizontal {
				rMinP, rMaxP = rankCenter[r]-rankThick[r]/2, rankCenter[r]+rankThick[r]/2
				if sg.x < rMaxP && sg.x+sg.w > rMinP {
					minC = min(minC, sg.y)
					maxC = max(maxC, sg.y+sg.h)
				}
			} else {
				rMinP, rMaxP = rankCenter[r]-rankThick[r]/2, rankCenter[r]+rankThick[r]/2
				if sg.y < rMaxP && sg.y+sg.h > rMinP {
					minC = min(minC, sg.x)
					maxC = max(maxC, sg.x+sg.w)
				}
			}
		}
		if minC > 1e8 {
			minC, maxC = 0, 0
		}
		rankMinCross[r] = minC
		rankMaxCross[r] = maxC
	}

	pairCount := map[[2]int]int{}
	for _, e := range edges {
		a, b := min(e.from, e.to), max(e.from, e.to)
		pairCount[[2]int{a, b}]++
	}
	pairSeen := map[[2]int]int{}

	// Route edges before emitting node labels (paths paint behind nodes or between borders).
	backMinCount, backMaxCount := 0, 0
	selfSeen := map[int]int{}
	for ei, e := range edges {
		u, v := nodes[e.from], nodes[e.to]
		key := [2]int{min(e.from, e.to), max(e.from, e.to)}
		pIdx := pairSeen[key]
		pairSeen[key] = pIdx + 1
		pTotal := pairCount[key]

		var pts [][2]float32
		var lx, ly float32

		switch {
		case e.from == e.to:
			k := selfSeen[e.from]
			selfSeen[e.from] = k + 1
			off := float32(28 + k*18)
			row := ranks[u.rank]
			ord := items[e.from].order
			if horizontal {
				cx := u.x + u.w/2
				if ord == len(row)-1 && ord > 0 {
					cy := u.y + u.h
					pts = [][2]float32{{cx - 8, cy}, {cx - 22, cy + off}, {cx + 22, cy + off}, {cx + 8, cy}}
					lx, ly = cx, cy+off+e.labelH/2+4
				} else {
					cy := u.y
					pts = [][2]float32{{cx - 8, cy}, {cx - 22, cy - off}, {cx + 22, cy - off}, {cx + 8, cy}}
					lx, ly = cx, cy-off-e.labelH/2-4
				}
			} else {
				cy := u.y + u.h/2
				if ord == 0 && len(row) > 1 {
					cx := u.x
					pts = [][2]float32{{cx, cy - 8}, {cx - off, cy - 22}, {cx - off, cy + 22}, {cx, cy + 8}}
					lx, ly = cx-off-e.labelW/2-6, cy
				} else {
					cx := u.x + u.w
					pts = [][2]float32{{cx, cy - 8}, {cx + off, cy - 22}, {cx + off, cy + 22}, {cx, cy + 8}}
					lx, ly = cx+off+e.labelW/2+6, cy
				}
			}

		case e.reversed:
			rLo := min(u.rank, v.rank)
			rHi := max(u.rank, v.rank)
			outerMin, outerMax := float32(1e9), float32(-1e9)
			for r := rLo; r <= rHi; r++ {
				outerMin = min(outerMin, rankMinCross[r])
				outerMax = max(outerMax, rankMaxCross[r])
			}
			uOrd, vOrd := items[e.from].order, items[e.to].order
			uLen, vLen := len(ranks[u.rank]), len(ranks[v.rank])
			blockMin := 0
			if uOrd > 0 {
				blockMin++
			}
			if vOrd > 0 {
				blockMin++
			}
			blockMax := 0
			if uOrd < uLen-1 {
				blockMax++
			}
			if vOrd < vLen-1 {
				blockMax++
			}
			useMin := false
			if blockMin < blockMax {
				useMin = true
			} else if blockMin == blockMax {
				uCross, vCross := items[e.from].crossPos, items[e.to].crossPos
				distMin := (uCross - outerMin) + (vCross - outerMin)
				distMax := (outerMax - uCross) + (outerMax - vCross)
				if distMin < distMax-1 {
					useMin = true
				}
			}
			var corridor float32
			if useMin {
				corridor = outerMin - 24 - float32(backMinCount)*20
				if e.label != "" {
					if horizontal {
						corridor -= e.labelH * 0.4
					} else {
						corridor -= e.labelW * 0.4
					}
				}
				backMinCount++
			} else {
				corridor = outerMax + 24 + float32(backMaxCount)*20
				if e.label != "" {
					if horizontal {
						corridor += e.labelH * 0.4
					} else {
						corridor += e.labelW * 0.4
					}
				}
				backMaxCount++
			}
			pts, lx, ly = routeFlowBackEdge(
				u, v, items[e.from], items[e.to],
				horizontal, reversedAxis, useMin, corridor,
				ranks, chStart, chEnd,
			)

		case len(e.dummies) > 0:
			sp, ep := startPort[ei], endPort[ei]
			pts = append(pts, sp)
			firstD := items[e.dummies[0]]
			rU, rV := items[e.from].rank, items[e.to].rank
			if horizontal {
				if abs32(sp[1]-firstD.crossPos) >= 1 {
					stagger := sideStagger(outPortIdx[ei], outPortTotal[ei], firstD.crossPos < sp[1])
					bendX := chStart[rU] + dirSign*min(rankGap[rU]*0.45, 14+stagger*7)
					pts = append(pts, [2]float32{bendX, sp[1]}, [2]float32{bendX, firstD.crossPos})
				}
				for idxD, di := range e.dummies {
					d := items[di]
					dcx, dcy := d.x+d.w/2, d.y+d.h/2
					if idxD > 0 {
						prev := items[e.dummies[idxD-1]]
						pcy := prev.y + prev.h/2
						if abs32(pcy-dcy) >= 1 {
							mx := (chStart[prev.rank] + chEnd[prev.rank]) / 2
							pts = append(pts, [2]float32{mx, pcy}, [2]float32{mx, dcy})
						}
					}
					pts = append(pts, [2]float32{dcx, dcy})
				}
				lastD := items[e.dummies[len(e.dummies)-1]]
				if abs32(lastD.crossPos-ep[1]) >= 1 {
					stagger := sideStagger(inPortIdx[ei], inPortTotal[ei], lastD.crossPos < ep[1])
					bendX2 := chEnd[rV-1] - dirSign*min(rankGap[rV-1]*0.45, 14+stagger*7)
					pts = append(pts, [2]float32{bendX2, lastD.crossPos}, [2]float32{bendX2, ep[1]})
				}
			} else {
				if abs32(sp[0]-firstD.crossPos) >= 1 {
					stagger := sideStagger(outPortIdx[ei], outPortTotal[ei], firstD.crossPos < sp[0])
					bendY := chStart[rU] + dirSign*min(rankGap[rU]*0.45, 14+stagger*7)
					pts = append(pts, [2]float32{sp[0], bendY}, [2]float32{firstD.crossPos, bendY})
				}
				for idxD, di := range e.dummies {
					d := items[di]
					dcx, dcy := d.x+d.w/2, d.y+d.h/2
					if idxD > 0 {
						prev := items[e.dummies[idxD-1]]
						pcx := prev.x + prev.w/2
						if abs32(pcx-dcx) >= 1 {
							my := (chStart[prev.rank] + chEnd[prev.rank]) / 2
							pts = append(pts, [2]float32{pcx, my}, [2]float32{dcx, my})
						}
					}
					pts = append(pts, [2]float32{dcx, dcy})
				}
				lastD := items[e.dummies[len(e.dummies)-1]]
				if abs32(lastD.crossPos-ep[0]) >= 1 {
					stagger := sideStagger(inPortIdx[ei], inPortTotal[ei], lastD.crossPos < ep[0])
					bendY2 := chEnd[rV-1] - dirSign*min(rankGap[rV-1]*0.45, 14+stagger*7)
					pts = append(pts, [2]float32{lastD.crossPos, bendY2}, [2]float32{ep[0], bendY2})
				}
			}
			pts = append(pts, ep)
			if e.labelDummy >= 0 {
				ld := items[e.labelDummy]
				lx, ly = ld.x+ld.w/2, ld.y+ld.h/2
			} else {
				lx, ly = polylineMidpoint(pts)
			}

		default:
			sp, ep := startPort[ei], endPort[ei]
			rU, rV := items[e.from].rank, items[e.to].rank
			if rU == rV {
				if horizontal {
					sideX := max(u.x+u.w, v.x+v.w) + 24 + float32(pIdx)*14
					pts = [][2]float32{{u.x + u.w, u.y + u.h/2}, {sideX, u.y + u.h/2}, {sideX, v.y + v.h/2}, {v.x + v.w, v.y + v.h/2}}
					lx, ly = sideX, (u.y+u.h/2+v.y+v.h/2)/2
				} else {
					sideY := max(u.y+u.h, v.y+v.h) + 24 + float32(pIdx)*14
					pts = [][2]float32{{u.x + u.w/2, u.y + u.h}, {u.x + u.w/2, sideY}, {v.x + v.w/2, sideY}, {v.x + v.w/2, v.y + v.h}}
					lx, ly = (u.x+u.w/2+v.x+v.w/2)/2, sideY
				}
			} else {
				bendNearTarget := fwdOut[e.from] == 1 && fwdIn[e.to] > 1
				var parallelBow float32
				if pTotal > 1 && e.label != "" {
					parallelBow = (float32(pIdx) - float32(pTotal-1)/2) * 14
				}
				effStart, effEnd := chStart[rU], chEnd[rU]
				if hdr := edgeSubgraphHeaderGap(e.from, e.to); hdr > 0 {
					if !reversedAxis {
						effEnd = min(effEnd, effEnd-hdr-4)
					} else {
						effStart = min(effStart, effStart-hdr-4)
					}
				}
				pts, lx, ly = routeAdjacentFlowEdge(
					sp, ep, effStart, effEnd,
					horizontal, dirSign, bendNearTarget, parallelBow,
					outPortIdx[ei], outPortTotal[ei],
					inPortIdx[ei], inPortTotal[ei],
				)
			}
		}

		pts = compactPolyline(pts)
		diag.Paths = append(diag.Paths, PathOp{
			Points:      pts,
			Smooth:      true,
			Style:       e.style,
			StartMarker: e.startM,
			EndMarker:   e.endM,
			Role:        RoleEdge,
		})
		if e.label != "" {
			if lx == 0 && ly == 0 {
				lx, ly = polylineMidpoint(pts)
			}
			diag.Labels = append(diag.Labels, LabelOp{
				Text:  e.label,
				X:     lx - e.labelW/2,
				Y:     ly - e.labelH/2,
				W:     e.labelW,
				H:     e.labelH,
				Size:  edgeFontSize,
				Align: 0,
				Role:  RoleEdgeLabel,
				Pill:  true,
			})
		}
	}

	// Emit nodes and normalize final diagram bounds.
	for _, n := range nodes {
		diag.Shapes = append(diag.Shapes, ShapeOp{
			Kind:   n.shape,
			Role:   RoleNode,
			X:      n.x,
			Y:      n.y,
			W:      n.w,
			H:      n.h,
			Radius: 6,
		})
		diag.Labels = append(diag.Labels, LabelOp{
			Text:  n.label,
			X:     n.x + (n.w-n.labelW)/2,
			Y:     n.y + (n.h-n.labelH)/2,
			W:     n.labelW,
			H:     n.labelH,
			Size:  nodeFontSize,
			Align: 0,
			Role:  RoleNode,
		})
	}
	normalizeDiagramBounds(&diag, outerPad)
	return diag, nil
}

func nodeInSubgraph(nodeSG, targetSG int, subgraphs []*flowSubgraph) bool {
	for si := nodeSG; si >= 0; si = subgraphs[si].parent {
		if si == targetSG {
			return true
		}
	}
	return false
}

func sortFlowRankByBarycenter(row []int, neighbors [][]int, items []*flowLayoutItem) {
	if len(row) <= 1 {
		return
	}
	bary := make(map[int]float64, len(row))
	for _, ii := range row {
		ns := neighbors[ii]
		if len(ns) == 0 {
			bary[ii] = float64(items[ii].order)
			continue
		}
		sum := 0.0
		for _, nb := range ns {
			sum += float64(items[nb].order)
		}
		bary[ii] = sum / float64(len(ns))
	}
	slices.SortStableFunc(row, func(a, b int) int {
		if bary[a] < bary[b] {
			return -1
		}
		if bary[a] > bary[b] {
			return 1
		}
		return items[a].order - items[b].order
	})
	for ord, ii := range row {
		items[ii].order = ord
	}
}

func relaxFlowRankCross(row []int, neighbors [][]int, items []*flowLayoutItem, gapFn func(prev, cur *flowLayoutItem) float32) {
	k := len(row)
	if k == 0 {
		return
	}
	target := make([]float32, k)
	for i, ii := range row {
		ns := neighbors[ii]
		if len(ns) == 0 {
			target[i] = items[ii].crossPos
			continue
		}
		var sum float32
		for _, nb := range ns {
			sum += items[nb].crossPos
		}
		target[i] = sum / float32(len(ns))
	}
	if k == 1 {
		items[row[0]].crossPos = target[0]
		return
	}

	offset := make([]float32, k)
	for i := 1; i < k; i++ {
		prev, cur := items[row[i-1]], items[row[i]]
		offset[i] = offset[i-1] + prev.rightHalf + gapFn(prev, cur) + cur.leftHalf
	}

	type pavBlock struct {
		sum   float32
		count int
	}
	blocks := make([]pavBlock, 0, k)
	for i := 0; i < k; i++ {
		blocks = append(blocks, pavBlock{sum: target[i] - offset[i], count: 1})
		for len(blocks) >= 2 {
			a := &blocks[len(blocks)-2]
			b := &blocks[len(blocks)-1]
			if a.sum/float32(a.count) <= b.sum/float32(b.count) {
				break
			}
			a.sum += b.sum
			a.count += b.count
			blocks = blocks[:len(blocks)-1]
		}
	}

	idx := 0
	for _, blk := range blocks {
		val := blk.sum / float32(blk.count)
		for j := 0; j < blk.count; j++ {
			items[row[idx]].crossPos = val + offset[idx]
			idx++
		}
	}
}

func flowPortOffset(n *flowNode, horizontal bool, k, total int) float32 {
	if total <= 1 {
		return 0
	}
	sideLen := n.w
	if horizontal {
		sideLen = n.h
	}
	var usable float32
	switch n.shape {
	case ShapeDiamond:
		usable = sideLen * 0.44
	case ShapeCircle:
		usable = sideLen * 0.50
	case ShapeHexagon, ShapeStadium, ShapeCylinder:
		usable = max(0, min(sideLen-16, sideLen*0.56))
	default:
		usable = max(0, min(sideLen-18, sideLen*0.64))
	}
	step := min(usable/float32(total-1), 26)
	return (float32(k) - float32(total-1)/2) * step
}

func flowPortPoint(n *flowNode, horizontal, reversedAxis, outgoing bool, off float32) [2]float32 {
	cx, cy := n.x+n.w/2, n.y+n.h/2
	rightSide := outgoing
	if reversedAxis {
		rightSide = !rightSide
	}

	if horizontal {
		maxHalf := max(1, n.h/2)
		if off > maxHalf {
			off = maxHalf
		}
		if off < -maxHalf {
			off = -maxHalf
		}
		py := cy + off
		var px float32
		switch n.shape {
		case ShapeDiamond:
			t := abs32(off) / maxHalf
			halfX := (n.w / 2) * (1 - t)
			if rightSide {
				px = cx + halfX
			} else {
				px = cx - halfX
			}
		case ShapeCircle:
			r := min(n.w, n.h) / 2
			dy := min(abs32(off), r)
			dx := float32(math.Sqrt(float64(max(0, r*r-dy*dy))))
			if rightSide {
				px = cx + dx
			} else {
				px = cx - dx
			}
		case ShapeStadium:
			r := min(n.w, n.h) / 2
			dy := min(abs32(off), r)
			dx := float32(math.Sqrt(float64(max(0, r*r-dy*dy))))
			if rightSide {
				px = n.x + n.w - r + dx
			} else {
				px = n.x + r - dx
			}
		case ShapeHexagon:
			inset := min(14, n.w*0.18)
			t := abs32(off) / maxHalf
			if rightSide {
				px = n.x + n.w - inset*t
			} else {
				px = n.x + inset*t
			}
		case ShapeParallelogram:
			skew := min(14, n.w*0.18)
			frac := (py - n.y) / max(1, n.h)
			if rightSide {
				px = n.x + n.w - skew*frac
			} else {
				px = n.x + skew*(1-frac)
			}
		default:
			if rightSide {
				px = n.x + n.w
			} else {
				px = n.x
			}
		}
		return [2]float32{px, py}
	}

	maxHalf := max(1, n.w/2)
	if off > maxHalf {
		off = maxHalf
	}
	if off < -maxHalf {
		off = -maxHalf
	}
	px := cx + off
	var py float32
	switch n.shape {
	case ShapeDiamond:
		t := abs32(off) / maxHalf
		halfY := (n.h / 2) * (1 - t)
		if rightSide {
			py = cy + halfY
		} else {
			py = cy - halfY
		}
	case ShapeCircle:
		r := min(n.w, n.h) / 2
		dx := min(abs32(off), r)
		dy := float32(math.Sqrt(float64(max(0, r*r-dx*dx))))
		if rightSide {
			py = cy + dy
		} else {
			py = cy - dy
		}
	default:
		if rightSide {
			py = n.y + n.h
		} else {
			py = n.y
		}
	}
	return [2]float32{px, py}
}

func routeAdjacentFlowEdge(
	sp, ep [2]float32,
	chStart, chEnd float32,
	horizontal bool,
	dirSign float32,
	bendNearTarget bool,
	parallelBow float32,
	outIdx, outTotal int,
	inIdx, inTotal int,
) (pts [][2]float32, lx, ly float32) {
	chSpan := abs32(chEnd - chStart)
	if horizontal {
		if abs32(sp[1]-ep[1]) < 1 {
			if abs32(parallelBow) >= 1 {
				midX := (chStart + chEnd) / 2
				bowY := sp[1] + parallelBow
				pts = [][2]float32{sp, {chStart + dirSign*min(chSpan*0.25, 12), bowY}, {chEnd - dirSign*min(chSpan*0.25, 12), bowY}, ep}
				return pts, midX, bowY
			}
			return [][2]float32{sp, ep}, (chStart + chEnd) / 2, sp[1]
		}
		if bendNearTarget {
			stagger := sideStagger(inIdx, inTotal, sp[1] < ep[1])
			bendX := chEnd - dirSign*min(chSpan*0.30, 14+stagger*7)
			pts = [][2]float32{sp, {bendX, sp[1]}, {bendX, ep[1]}, ep}
			return pts, (chStart + bendX) / 2, sp[1]
		}
		stagger := sideStagger(outIdx, outTotal, ep[1] < sp[1])
		bendX := chStart + dirSign*min(chSpan*0.30, 14+stagger*7)
		pts = [][2]float32{sp, {bendX, sp[1]}, {bendX, ep[1]}, ep}
		return pts, (bendX + chEnd) / 2, ep[1]
	}

	if abs32(sp[0]-ep[0]) < 1 {
		if abs32(parallelBow) >= 1 {
			midY := (chStart + chEnd) / 2
			bowX := sp[0] + parallelBow
			pts = [][2]float32{sp, {bowX, chStart + dirSign*min(chSpan*0.25, 12)}, {bowX, chEnd - dirSign*min(chSpan*0.25, 12)}, ep}
			return pts, bowX, midY
		}
		return [][2]float32{sp, ep}, sp[0], (chStart + chEnd) / 2
	}
	if bendNearTarget {
		stagger := sideStagger(inIdx, inTotal, sp[0] < ep[0])
		bendY := chEnd - dirSign*min(chSpan*0.30, 14+stagger*7)
		pts = [][2]float32{sp, {sp[0], bendY}, {ep[0], bendY}, ep}
		return pts, sp[0], (chStart + bendY) / 2
	}
	stagger := sideStagger(outIdx, outTotal, ep[0] < sp[0])
	bendY := chStart + dirSign*min(chSpan*0.30, 14+stagger*7)
	pts = [][2]float32{sp, {sp[0], bendY}, {ep[0], bendY}, ep}
	return pts, ep[0], (bendY + chEnd) / 2
}

func routeFlowBackEdge(
	u, v *flowNode,
	uIt, vIt *flowLayoutItem,
	horizontal, reversedAxis, useMin bool,
	corridor float32,
	ranks [][]int,
	chStart, chEnd []float32,
) (pts [][2]float32, lx, ly float32) {
	uBlocked := (useMin && uIt.order > 0) || (!useMin && uIt.order < len(ranks[uIt.rank])-1)
	vBlocked := (useMin && vIt.order > 0) || (!useMin && vIt.order < len(ranks[vIt.rank])-1)

	backStart := func(n *flowNode, it *flowLayoutItem, targetRank int, blocked bool) [][2]float32 {
		if !blocked {
			if horizontal {
				sideY := n.y + n.h
				if useMin {
					sideY = n.y
				}
				return [][2]float32{{n.x + n.w/2, sideY}, {n.x + n.w/2, corridor}}
			}
			sideX := n.x + n.w
			if useMin {
				sideX = n.x
			}
			return [][2]float32{{sideX, n.y + n.h/2}, {corridor, n.y + n.h/2}}
		}
		chIdx := it.rank - 1
		forwardToTarget := targetRank > it.rank
		if forwardToTarget {
			chIdx = it.rank
		}
		if chIdx < 0 {
			chIdx = 0
		}
		if chIdx >= len(chStart)-1 {
			chIdx = len(chStart) - 2
		}
		chMid := (chStart[chIdx] + chEnd[chIdx]) / 2
		leaveTowardHigh := forwardToTarget != reversedAxis
		if horizontal {
			px := n.x
			if leaveTowardHigh {
				px = n.x + n.w
			}
			return [][2]float32{{px, n.y + n.h/2}, {chMid, n.y + n.h/2}, {chMid, corridor}}
		}
		py := n.y
		if leaveTowardHigh {
			py = n.y + n.h
		}
		return [][2]float32{{n.x + n.w/2, py}, {n.x + n.w/2, chMid}, {corridor, chMid}}
	}

	sPts := backStart(u, uIt, vIt.rank, uBlocked)
	ePts := backStart(v, vIt, uIt.rank, vBlocked)
	pts = append(pts, sPts...)
	for i := len(ePts) - 1; i >= 0; i-- {
		pts = append(pts, ePts[i])
	}
	cStart := sPts[len(sPts)-1]
	cEnd := ePts[len(ePts)-1]
	if horizontal {
		lx, ly = (cStart[0]+cEnd[0])/2, corridor
	} else {
		lx, ly = corridor, (cStart[1]+cEnd[1])/2
	}
	return pts, lx, ly
}

func polylineMidpoint(pts [][2]float32) (float32, float32) {
	if len(pts) == 0 {
		return 0, 0
	}
	if len(pts) == 1 {
		return pts[0][0], pts[0][1]
	}
	total := 0.0
	segs := make([]float64, len(pts)-1)
	for i := 0; i < len(pts)-1; i++ {
		dx := float64(pts[i+1][0] - pts[i][0])
		dy := float64(pts[i+1][1] - pts[i][1])
		d := math.Hypot(dx, dy)
		segs[i] = d
		total += d
	}
	target := total * 0.5
	acc := 0.0
	for i, d := range segs {
		if acc+d >= target && d > 0 {
			t := float32((target - acc) / d)
			return pts[i][0] + (pts[i+1][0]-pts[i][0])*t, pts[i][1] + (pts[i+1][1]-pts[i][1])*t
		}
		acc += d
	}
	last := pts[len(pts)-1]
	return last[0], last[1]
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func parseSubgraphHeader(rest string, idx int) (id, title string) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return fmt.Sprintf("sg_%d", idx), fmt.Sprintf("Group %d", idx+1)
	}
	if br := strings.IndexByte(rest, '['); br >= 0 && strings.HasSuffix(rest, "]") {
		id = strings.TrimSpace(rest[:br])
		title = normalizeLabel(rest[br+1 : len(rest)-1])
		if id == "" {
			id = fmt.Sprintf("sg_%d", idx)
		}
		return id, title
	}
	if sp := strings.IndexAny(rest, " \t"); sp >= 0 {
		first := rest[:sp]
		second := strings.TrimSpace(rest[sp+1:])
		if strings.HasPrefix(second, "\"") || strings.Contains(rest, "[") {
			return first, normalizeLabel(second)
		}
	}
	return rest, normalizeLabel(rest)
}

type flowLinkOp struct {
	style  EdgeKind
	startM MarkerKind
	endM   MarkerKind
	label  string
}

func splitFlowChain(line string) ([]string, []flowLinkOp) {
	var segs []string
	var ops []flowLinkOp
	start := 0
	inQuote := byte(0)
	depth := 0
	n := len(line)
	for i := 0; i < n; {
		c := line[i]
		if inQuote != 0 {
			if c == '\\' && i+1 < n {
				i += 2
				continue
			}
			if c == inQuote {
				inQuote = 0
			}
			i++
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			i++
			continue
		}
		if c == '[' || c == '(' || c == '{' {
			depth++
			i++
			continue
		}
		if (c == ']' || c == ')' || c == '}') && depth > 0 {
			depth--
			i++
			continue
		}
		if depth == 0 {
			if op, opLen, ok := matchFlowEdge(line[i:]); ok {
				segs = append(segs, strings.TrimSpace(line[start:i]))
				ops = append(ops, op)
				i += opLen
				start = i
				continue
			}
		}
		i++
	}
	tail := strings.TrimSpace(line[start:])
	if tail != "" || len(segs) > 0 {
		segs = append(segs, tail)
	}
	return segs, ops
}

var flowEdgePrefixes = []struct {
	tok    string
	style  EdgeKind
	startM MarkerKind
	endM   MarkerKind
}{
	{"<-.->", EdgeDashed, MarkerArrow, MarkerArrow},
	{"<-->", EdgeSolid, MarkerArrow, MarkerArrow},
	{"<==>", EdgeThick, MarkerArrow, MarkerArrow},
	{"-.->", EdgeDashed, MarkerNone, MarkerArrow},
	{"-.-", EdgeDashed, MarkerNone, MarkerNone},
	{"o--o", EdgeSolid, MarkerCircle, MarkerCircle},
	{"x--x", EdgeSolid, MarkerCross, MarkerCross},
	{"==>", EdgeThick, MarkerNone, MarkerArrow},
	{"===", EdgeThick, MarkerNone, MarkerNone},
	{"-->", EdgeSolid, MarkerNone, MarkerArrow},
	{"---", EdgeSolid, MarkerNone, MarkerNone},
	{"--o", EdgeSolid, MarkerNone, MarkerCircle},
	{"--x", EdgeSolid, MarkerNone, MarkerCross},
}

func matchFlowEdge(s string) (flowLinkOp, int, bool) {
	// 1. Check standard arrow operators first (optionally followed by |label|)
	// so tokens like "--x", "---", "-->", "-.-" aren't misread as inline labels.
	for _, p := range flowEdgePrefixes {
		if strings.HasPrefix(s, p.tok) {
			op := flowLinkOp{style: p.style, startM: p.startM, endM: p.endM}
			consumed := len(p.tok)
			rest := strings.TrimLeft(s[consumed:], " \t")
			if strings.HasPrefix(rest, "|") {
				if end := strings.IndexByte(rest[1:], '|'); end >= 0 {
					op.label = normalizeLabel(rest[1 : 1+end])
					ws := len(s[consumed:]) - len(rest)
					consumed += ws + 1 + end + 1
				}
			}
			return op, consumed, true
		}
	}

	// 2. Check inline text links, both spaced ("-- label -->") and compact ("--label-->").
	for _, inline := range []struct {
		open   string
		style  EdgeKind
		closes []struct {
			tok  string
			endM MarkerKind
		}
	}{
		{
			open:  "-.",
			style: EdgeDashed,
			closes: []struct {
				tok  string
				endM MarkerKind
			}{
				{".->", MarkerArrow},
				{".-", MarkerNone},
			},
		},
		{
			open:  "==",
			style: EdgeThick,
			closes: []struct {
				tok  string
				endM MarkerKind
			}{
				{"==>", MarkerArrow},
				{"===", MarkerNone},
			},
		},
		{
			open:  "--",
			style: EdgeSolid,
			closes: []struct {
				tok  string
				endM MarkerKind
			}{
				{"-->", MarkerArrow},
				{"---", MarkerNone},
			},
		},
	} {
		if !strings.HasPrefix(s, inline.open) {
			continue
		}
		afterOpen := s[len(inline.open):]
		bestEnd := -1
		bestLen := 0
		bestEndM := MarkerNone
		for _, cl := range inline.closes {
			idx := strings.Index(afterOpen, cl.tok)
			if idx < 0 {
				continue
			}
			if bestEnd < 0 || idx < bestEnd || (idx == bestEnd && len(cl.tok) > bestLen) {
				bestEnd = idx
				bestLen = len(cl.tok)
				bestEndM = cl.endM
			}
		}
		if bestEnd >= 0 {
			label := normalizeLabel(afterOpen[:bestEnd])
			return flowLinkOp{
				style: inline.style,
				endM:  bestEndM,
				label: label,
			}, len(inline.open) + bestEnd + bestLen, true
		}
	}

	return flowLinkOp{}, 0, false
}

func splitAmpersand(seg string) []string {
	var out []string
	inQuote := byte(0)
	depth := 0
	start := 0
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		if inQuote != 0 {
			if c == '\\' && i+1 < len(seg) {
				i++
				continue
			}
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			continue
		}
		switch c {
		case '[', '(', '{':
			depth++
		case ']', ')', '}':
			if depth > 0 {
				depth--
			}
		case '&':
			if depth == 0 {
				if p := strings.TrimSpace(seg[start:i]); p != "" {
					out = append(out, p)
				}
				start = i + 1
			}
		}
	}
	if p := strings.TrimSpace(seg[start:]); p != "" {
		out = append(out, p)
	}
	return out
}

func parseFlowNodeExpr(expr string) (id, label string, shape ShapeKind, explicit, ok bool) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return "", "", ShapeRect, false, false
	}
	// Strip optional :::class annotation.
	if idx := strings.Index(expr, ":::"); idx >= 0 {
		expr = strings.TrimSpace(expr[:idx])
	}
	delims := strings.IndexAny(expr, "[({")
	if delims < 0 {
		return expr, expr, ShapeRound, false, isValidNodeID(expr)
	}
	id = strings.TrimSpace(expr[:delims])
	if !isValidNodeID(id) {
		return "", "", ShapeRect, false, false
	}
	rest := strings.TrimSpace(expr[delims:])
	for _, pat := range []struct {
		open, close string
		shape       ShapeKind
	}{
		{"(((", ")))", ShapeCircle},
		{"((", "))", ShapeCircle},
		{"([", "])", ShapeStadium},
		{"[[", "]]", ShapeSubroutine},
		{"[(", ")]", ShapeCylinder},
		{"{{", "}}", ShapeHexagon},
		{"[/", "/]", ShapeParallelogram},
		{"[\\", "\\]", ShapeParallelogram},
		{"[", "]", ShapeRect},
		{"(", ")", ShapeRound},
		{"{", "}", ShapeDiamond},
	} {
		if strings.HasPrefix(rest, pat.open) && strings.HasSuffix(rest, pat.close) && len(rest) >= len(pat.open)+len(pat.close) {
			inner := rest[len(pat.open) : len(rest)-len(pat.close)]
			return id, normalizeLabel(inner), pat.shape, true, true
		}
	}
	return id, id, ShapeRound, false, true
}

func isValidNodeID(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		if r == ' ' || r == '\t' || r == '[' || r == ']' || r == '(' || r == ')' || r == '{' || r == '}' {
			return false
		}
	}
	return true
}
