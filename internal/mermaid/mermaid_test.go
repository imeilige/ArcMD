package mermaid

import (
	"math"
	"strings"
	"testing"
)

func assertDiagramBounds(t *testing.T, d Diagram) {
	t.Helper()
	if d.W <= 0 || d.H <= 0 {
		t.Fatalf("expected positive diagram dimensions, got %vx%v", d.W, d.H)
	}
	for i, s := range d.Shapes {
		if math.IsNaN(float64(s.X)) || math.IsNaN(float64(s.Y)) || s.X < -0.5 || s.Y < -0.5 || s.X+s.W > d.W+0.5 || s.Y+s.H > d.H+0.5 {
			t.Fatalf("shape[%d] out of bounds (%vx%v): %+v", i, d.W, d.H, s)
		}
		if s.W <= 0 || s.H <= 0 {
			t.Fatalf("shape[%d] non-positive size: %+v", i, s)
		}
	}
	for i, p := range d.Paths {
		if len(p.Points) < 2 {
			t.Fatalf("path[%d] has fewer than 2 points: %+v", i, p)
		}
		for _, pt := range p.Points {
			if pt[0] < -0.5 || pt[1] < -0.5 || pt[0] > d.W+0.5 || pt[1] > d.H+0.5 {
				t.Fatalf("path[%d] point %v out of bounds (%vx%v)", i, pt, d.W, d.H)
			}
		}
	}
	for i, lb := range d.Labels {
		if lb.X < -0.5 || lb.Y < -0.5 || lb.X+lb.W > d.W+0.5 || lb.Y+lb.H > d.H+0.5 {
			t.Fatalf("label[%d] %q out of bounds (%vx%v): %+v", i, lb.Text, d.W, d.H, lb)
		}
	}
}

func TestFlowchartLayoutsAndEdgeLabels(t *testing.T) {
	src := `
%%{init: {'theme':'base'}}%%
flowchart LR
	A([Start]) -- Init --> B{Ready?}
	B --Yes--> C[(Database)]
	B -.Maybe.-> D[[Subroutine]]
	C ==>|Commit| E((End))
	D ==Fast==> F[Notify]
	F --> E
	C -.-> A %% back edge cycle
	D --> D
	subgraph Core[Core Services]
		direction LR
		C
		D
	end
`
	d, err := ParseAndLayout(src, nil)
	if err != nil {
		t.Fatalf("ParseAndLayout failed: %v", err)
	}
	if d.Kind != "flowchart" {
		t.Fatalf("Kind = %q, want flowchart", d.Kind)
	}
	assertDiagramBounds(t, d)

	var shapes = map[ShapeKind]int{}
	for _, s := range d.Shapes {
		shapes[s.Kind]++
	}
	for _, want := range []ShapeKind{ShapeStadium, ShapeDiamond, ShapeCylinder, ShapeSubroutine, ShapeCircle, ShapeRect, ShapeRound} {
		if shapes[want] == 0 {
			t.Fatalf("expected shape kind %v to be present; counts=%v", want, shapes)
		}
	}

	labelsSeen := map[string]bool{}
	for _, lb := range d.Labels {
		labelsSeen[lb.Text] = true
	}
	for _, want := range []string{"Start", "Ready?", "Database", "Subroutine", "End", "Notify", "Init", "Yes", "Maybe", "Commit", "Fast", "Core Services"} {
		if !labelsSeen[want] {
			t.Fatalf("missing label %q in %v", want, labelsSeen)
		}
	}

	// Ensure nodes don't overlap each other.
	var nodeBoxes []ShapeOp
	for _, s := range d.Shapes {
		if s.Role == RoleNode {
			nodeBoxes = append(nodeBoxes, s)
		}
	}
	if len(nodeBoxes) != 6 {
		t.Fatalf("expected 6 node shapes, got %d", len(nodeBoxes))
	}
	for i := 0; i < len(nodeBoxes); i++ {
		for j := i + 1; j < len(nodeBoxes); j++ {
			a, b := nodeBoxes[i], nodeBoxes[j]
			overlapX := a.X < b.X+b.W && b.X < a.X+a.W
			overlapY := a.Y < b.Y+b.H && b.Y < a.Y+a.H
			if overlapX && overlapY {
				t.Fatalf("overlapping nodes %+v and %+v", a, b)
			}
		}
	}
}

func TestFlowchartAmpersandAndInlineMinusLinks(t *testing.T) {
	src := `graph TD
A[Input] --x B[Reject]
A --> C & D
C & D --> E{Merge<br/>Gate}`
	d, err := ParseAndLayout(src, nil)
	if err != nil {
		t.Fatalf("ParseAndLayout failed: %v", err)
	}
	assertDiagramBounds(t, d)

	var foundCross, foundMultiline bool
	for _, p := range d.Paths {
		if p.EndMarker == MarkerCross {
			foundCross = true
		}
	}
	for _, lb := range d.Labels {
		if strings.Contains(lb.Text, "Merge\nGate") {
			foundMultiline = true
		}
	}
	if !foundCross {
		t.Fatalf("expected MarkerCross on --x edge")
	}
	if !foundMultiline {
		t.Fatalf("expected multiline newline label for <br/>")
	}
}

func pointInBox(pt [2]float32, box ShapeOp, pad float32) bool {
	return pt[0] >= box.X-pad && pt[0] <= box.X+box.W+pad &&
		pt[1] >= box.Y-pad && pt[1] <= box.Y+box.H+pad
}

func segmentCutsRectInterior(a, b [2]float32, box ShapeOp, inset float32) bool {
	x0, y0 := box.X+inset, box.Y+inset
	x1, y1 := box.X+box.W-inset, box.Y+box.H-inset
	if x0 >= x1 || y0 >= y1 {
		return false
	}
	dx := b[0] - a[0]
	dy := b[1] - a[1]
	t0, t1 := float32(0), float32(1)
	clip := func(p, q float32) bool {
		if p == 0 {
			return q >= 0
		}
		r := q / p
		if p < 0 {
			if r > t1 {
				return false
			}
			if r > t0 {
				t0 = r
			}
		} else {
			if r < t0 {
				return false
			}
			if r < t1 {
				t1 = r
			}
		}
		return true
	}
	return clip(-dx, a[0]-x0) &&
		clip(dx, x1-a[0]) &&
		clip(-dy, a[1]-y0) &&
		clip(dy, y1-a[1]) &&
		t0 < t1
}

func assertNoPathCutsNonEndpointNodes(t *testing.T, d Diagram) {
	t.Helper()
	var nodes []ShapeOp
	for _, s := range d.Shapes {
		if s.Role == RoleNode {
			nodes = append(nodes, s)
		}
	}
	for pi, p := range d.Paths {
		if len(p.Points) < 2 {
			continue
		}
		startPt := p.Points[0]
		endPt := p.Points[len(p.Points)-1]
		for si := 0; si < len(p.Points)-1; si++ {
			a, b := p.Points[si], p.Points[si+1]
			for ni, box := range nodes {
				if pointInBox(startPt, box, 2) || pointInBox(endPt, box, 2) {
					continue
				}
				if segmentCutsRectInterior(a, b, box, 1) {
					t.Fatalf("path[%d] seg %d (%v -> %v) cuts non-endpoint node[%d] %+v", pi, si, a, b, ni, box)
				}
			}
		}
	}
}

func assertNoEdgeLabelOverlapsNode(t *testing.T, d Diagram) {
	t.Helper()
	var nodes []ShapeOp
	for _, s := range d.Shapes {
		if s.Role == RoleNode {
			nodes = append(nodes, s)
		}
	}
	for _, lb := range d.Labels {
		if lb.Role != RoleEdgeLabel {
			continue
		}
		lx0, ly0 := lb.X-4, lb.Y-1
		lx1, ly1 := lb.X+lb.W+4, lb.Y+lb.H+1
		for ni, box := range nodes {
			if lx0 < box.X+box.W && box.X < lx1 && ly0 < box.Y+box.H && box.Y < ly1 {
				t.Fatalf("edge label %q (%+v) overlaps node[%d] %+v", lb.Text, lb, ni, box)
			}
		}
	}
}

func TestFlowchartIssue163MultiRankLayout(t *testing.T) {
	src := `flowchart LR
    PCB[PCB安装底壳] --> C{上夹具测试}
    C -->|通过| D[安装底壳,打胶]
    C -.->|未通过| R[返工]

    D --> A{上线检查1}
    A -->|上线| E[超声波焊接]
    A -.->|未上线| R

    E --> B{上线检查2}
    B -->|上线| F[允许打包,RFID绑卡]
    B -.->|未上线| R

    F --> G[产测通过]`

	d, err := ParseAndLayout(src, nil)
	if err != nil {
		t.Fatalf("ParseAndLayout failed: %v", err)
	}
	assertDiagramBounds(t, d)

	var nodeBoxes []ShapeOp
	for _, s := range d.Shapes {
		if s.Role == RoleNode {
			nodeBoxes = append(nodeBoxes, s)
		}
	}
	if len(nodeBoxes) != 9 {
		t.Fatalf("expected 9 node shapes, got %d", len(nodeBoxes))
	}
	if len(d.Paths) != 10 {
		t.Fatalf("expected 10 paths, got %d", len(d.Paths))
	}
	assertNoOverlap(t, nodeBoxes)
	assertNoLabelOverlap(t, d.Labels)
	assertNoEdgeLabelOverlapsNode(t, d)
	assertNoPathCutsNonEndpointNodes(t, d)

	labelPos := map[string]LabelOp{}
	for _, lb := range d.Labels {
		if lb.Role == RoleNode {
			labelPos[lb.Text] = lb
		}
	}
	for _, want := range []string{
		"PCB安装底壳", "上夹具测试", "安装底壳,打胶", "返工",
		"上线检查1", "超声波焊接", "上线检查2", "允许打包,RFID绑卡", "产测通过",
	} {
		if _, ok := labelPos[want]; !ok {
			t.Fatalf("missing node label %q", want)
		}
	}

	var edgeLblCount int
	for _, lb := range d.Labels {
		if lb.Role == RoleEdgeLabel {
			edgeLblCount++
		}
	}
	if edgeLblCount != 6 {
		t.Fatalf("expected 6 edge labels, got %d", edgeLblCount)
	}

	// Main flow node F ("允许打包,RFID绑卡") should sit above R ("返工"), aligned with G ("产测通过").
	fLbl, rLbl, gLbl := labelPos["允许打包,RFID绑卡"], labelPos["返工"], labelPos["产测通过"]
	fCY := fLbl.Y + fLbl.H/2
	rCY := rLbl.Y + rLbl.H/2
	gCY := gLbl.Y + gLbl.H/2
	if fCY >= rCY {
		t.Fatalf("expected F above R, got F.cy=%.1f R.cy=%.1f", fCY, rCY)
	}
	if math.Abs(float64(fCY-gCY)) > 4 {
		t.Fatalf("expected F and G roughly aligned vertically, got F.cy=%.1f G.cy=%.1f", fCY, gCY)
	}

	// The 3 dashed edges into R should arrive at distinct Y ports.
	var rEndYs []float32
	for _, p := range d.Paths {
		if p.Style == EdgeDashed {
			rEndYs = append(rEndYs, p.Points[len(p.Points)-1][1])
		}
	}
	if len(rEndYs) != 3 {
		t.Fatalf("expected 3 dashed edges into R, got %d", len(rEndYs))
	}
	for i := 0; i < len(rEndYs); i++ {
		for j := i + 1; j < len(rEndYs); j++ {
			if math.Abs(float64(rEndYs[i]-rEndYs[j])) < 2 {
				t.Fatalf("expected distinct arrival Y ports on R, got %v", rEndYs)
			}
		}
	}
}

func TestFlowchartMultiRankAllDirections(t *testing.T) {
	body := `
	A[Start] --> B{Check 1}
	B -->|ok| C[Step 2]
	B -.->|fail| R[Rework]
	C --> D{Check 2}
	D -->|ok| E[Pack]
	D -.->|retry| R
	E --> F[Done]
	D -.-> B
	subgraph Flow[Main Flow]
		C
		D
	end
`
	for _, dir := range []string{"LR", "RL", "TD", "BT"} {
		t.Run(dir, func(t *testing.T) {
			d, err := ParseAndLayout("flowchart "+dir+"\n"+body, nil)
			if err != nil {
				t.Fatalf("ParseAndLayout %s failed: %v", dir, err)
			}
			assertDiagramBounds(t, d)
			var nodeBoxes []ShapeOp
			for _, s := range d.Shapes {
				if s.Role == RoleNode {
					nodeBoxes = append(nodeBoxes, s)
				}
			}
			assertNoOverlap(t, nodeBoxes)
			assertNoLabelOverlap(t, d.Labels)
			assertNoEdgeLabelOverlapsNode(t, d)
			assertNoPathCutsNonEndpointNodes(t, d)
		})
	}
}

func TestSequenceDiagramFeaturesAndLayout(t *testing.T) {
	src := `
sequenceDiagram
	autonumber
	actor U as User App
	participant API as Gateway
	participant DB as Storage

	U->>+API: POST /v1/notes (very long payload label to widen span)
	Note right of U: Client holds token
	alt Cache hit
		API-->>U: 200 OK (Cached)
	else Cache miss
		API->>+DB: SELECT * FROM notes
		Note over API,DB: Transactional read
		DB-->>-API: Rows
		API->>API: Serialize response
		API-->>-U: 200 OK
	end
	loop Every 30s
		U->API: Heartbeat
	end
`
	d, err := ParseAndLayout(src, nil)
	if err != nil {
		t.Fatalf("ParseAndLayout sequence failed: %v", err)
	}
	if d.Kind != "sequence" {
		t.Fatalf("Kind = %q, want sequence", d.Kind)
	}
	assertDiagramBounds(t, d)

	var actors, notes, activations, pentagons, frags int
	for _, s := range d.Shapes {
		switch s.Role {
		case RoleActor:
			actors++
		case RoleNote:
			notes++
		case RoleActivation:
			activations++
		case RoleFragment:
			frags++
			if s.Kind == ShapePentagon {
				pentagons++
			}
		}
	}
	// 3 participants drawn at both top and bottom => 6 ShapeOp with RoleActor.
	if actors != 6 {
		t.Fatalf("expected 6 actor/participant shapes (top+bottom), got %d", actors)
	}
	if notes != 2 {
		t.Fatalf("expected 2 note boxes, got %d", notes)
	}
	// API activated by ->>+ and DB activated by ->>+ => 2 activation bars.
	if activations != 2 {
		t.Fatalf("expected 2 activation bars, got %d", activations)
	}
	if pentagons != 2 || frags < 4 {
		t.Fatalf("expected 2 fragment pentagons (alt, loop) and boxes, got pentagons=%d frags=%d", pentagons, frags)
	}

	var numbered bool
	for _, lb := range d.Labels {
		if strings.HasPrefix(lb.Text, "1. POST /v1/notes") {
			numbered = true
		}
	}
	if !numbered {
		t.Fatalf("expected autonumber prefix on first message")
	}

	// Verify User-to-Gateway span expanded enough for the long message label.
	var actorCenters []float32
	for _, s := range d.Shapes {
		if s.Role == RoleActor {
			actorCenters = append(actorCenters, s.X+s.W/2)
		}
	}
	userX, apiX := actorCenters[0], actorCenters[2]
	if span := apiX - userX; span < 300 {
		t.Fatalf("expected wide span between User and Gateway for long label, got %.1f", span)
	}
}

func TestSequenceExplicitActivateAndParErrors(t *testing.T) {
	okSrc := `sequenceDiagram
	A->>B: Ping
	activate B
	par Background
		B-->>C: Log
	and Notify
		B-->>D: Webhook
	end
	deactivate B`
	d, err := ParseAndLayout(okSrc, nil)
	if err != nil {
		t.Fatalf("valid par sequence failed: %v", err)
	}
	assertDiagramBounds(t, d)

	var actCount int
	for _, s := range d.Shapes {
		if s.Role == RoleActivation {
			actCount++
		}
	}
	if actCount != 1 {
		t.Fatalf("expected 1 explicit activation, got %d", actCount)
	}

	for _, bad := range []struct {
		name string
		src  string
	}{
		{"empty", "   \n%% only comment\n"},
		{"unsupported", "gantt\n title X"},
		{"empty_seq", "sequenceDiagram\n"},
		{"unclosed_loop", "sequenceDiagram\nloop Retry\nA->>B: Try"},
		{"extra_end", "sequenceDiagram\nA->>B: Hi\nend"},
	} {
		t.Run(bad.name, func(t *testing.T) {
			if _, err := ParseAndLayout(bad.src, nil); err == nil {
				t.Fatalf("expected error for %s, got nil", bad.name)
			}
		})
	}
}

func TestComplexMultiPhaseSequenceCompactWidthAndRectColors(t *testing.T) {
	src := `sequenceDiagram
  participant User as Client
  participant CoreSvc as CoreService
  participant Gateway as Gateway
  participant MQ as MessageQueue
  participant Worker as RemoteWorker

  rect rgb(200,250,200)
  note over User,CoreSvc: Authoring Phase
    User ->> CoreSvc: 1.1 Create item
    CoreSvc ->> CoreSvc: 1.2 Attach resources / configure parameters
    User ->> CoreSvc: 1.3 Save draft

    User ->> CoreSvc: 2.1 Submit for review
    alt Restricted pattern detected
      ScriptSvc ->> User: 2.2 Reject publication
    else Passed check
      CoreSvc ->> User: 2.3 Publish succeeded
    end
  end
  rect rgb(200,200,250)
    note over User,Worker: Testing Phase
    User ->> CoreSvc: 3.1 Trigger test run
    CoreSvc ->> Gateway: 3.2 RPC invoke
    Gateway ->> Worker: 3.3 HTTP request
    Worker -->> Worker: 3.4 Execute asynchronously
    Worker ->> Gateway: 3.5 RPC response
    Gateway ->> MQ: 3.6 Publish test result
    MQ -->> CoreSvc: 3.7 Consume message
    CoreSvc ->> CoreSvc: 3.8 Update test status
    CoreSvc ->> User: 3.9 View test result in monitor
  end
  rect rgb(134, 190, 220)
    note over User,CoreSvc: Release Phase
    User ->> CoreSvc: 4.1 Export bundle
    CoreSvc ->> User: 4.2 Download archive
    User ->> CoreSvc: 4.3 Import bundle to target environment
    CoreSvc ->> CoreSvc: 4.4 Parse, persist, and auto-publish
  end
  rect rgb(200,250,250)
    note over User,Worker: Production Execution Phase
    User ->> CoreSvc: 5.1 Submit execution job
    CoreSvc ->> Gateway: 5.2 RPC invoke
    Gateway ->> Worker: 5.3 HTTP request
    Worker ->> Worker: 5.4 Execute asynchronously
    Worker ->> Gateway: 5.5 RPC response
    Gateway ->> MQ: 5.6 Publish job result
    MQ -->> CoreSvc: 5.7 Consume message
    CoreSvc ->> CoreSvc: 5.8 Update job status
    CoreSvc ->> User: 5.9 View execution result in monitor
  end`

	d, err := ParseAndLayout(src, nil)
	if err != nil {
		t.Fatalf("ParseAndLayout failed: %v", err)
	}
	assertDiagramBounds(t, d)

	// Wrapping self-loops and adjacent labels keeps the 6-participant diagram compact.
	if d.W > 1050 {
		t.Fatalf("expected compact diagram width <= 1050 for 6 participants, got %.1f", d.W)
	}
	if d.H < 1200 {
		t.Fatalf("expected full multi-phase vertical height >= 1200, got %.1f", d.H)
	}
	coloredRects := 0
	for _, s := range d.Shapes {
		if s.Role == RoleFragment && s.Fill[3] > 0 {
			coloredRects++
		}
	}
	if coloredRects != 4 {
		t.Fatalf("expected 4 colored rect phases, got %d", coloredRects)
	}
}
