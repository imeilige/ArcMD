package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func TestMathSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render formulas")
	for _, name := range []string{"reading", "editing", "editing-selection", "editing-dark", "editing-narrow", "error", "empty", "accents", "fractions"} {
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			source := `\int_0^\infty x^2 e^{-x} dx = 2`
			if name == "error" {
				source = `\frac{a}`
			}
			if name == "empty" {
				source = ""
			}
			prose := "公式与文字一起，留在纸面上。"
			if name == "accents" {
				source = `\vec{F} \quad \hat\theta \quad \hat{x} \quad \ddot{y} \quad \overline{\vec{F}} \quad \widehat{\frac{a}{b}} \\` + "\n" +
					`e^{\hat{x}} \quad a_{\dot{y}} \quad a_{b_{\dot{y}}} \quad a_{b_{c_{d_{\hat{x}}}}}`
				prose = `行内公式：$\vec{F}$、$\hat\theta$、$\overline{\mathrm{e}}$、$\overline{\mathrm{ee}}$ 与 $\left(\mathrm{ee}\right)$。`
			}
			if name == "fractions" {
				source = `b=\frac{1}{\sqrt3} \quad \frac{k}{\theta} \quad \sqrt{\overline{\vec{F}}}`
				prose = `行内公式：$b=\frac{1}{\sqrt3}$ 和 $\frac{k}{\theta}$。`
			}
			doc := editor.ImportMarkdown("# 数学笔记\n\n从一个积分开始。\n\n$$\n" + source + "\n$$\n\n" + prose + "\n\n$$\ne^{ix} = \\cos x + i \\sin x\n$$\n\n$$\n\\frac{a+b}{2} + \\sqrt{x^2+y^2}\n$$")
			encoded, err := doc.Encode()
			if err != nil {
				t.Fatal(err)
			}
			if err := vault.Write(root(a), "Math.arcmd", encoded); err != nil {
				t.Fatal(err)
			}
			a.refreshTree()
			a.open("Math.arcmd")
			tt.Frame()
			if strings.Contains(name, "dark") {
				tt.SetDark(true)
			}
			if strings.Contains(name, "narrow") {
				tt.SetSize(540, 780)
			}
			if name != "reading" && name != "accents" && name != "fractions" {
				focusDocument(a, tt)
				for _, leaf := range a.doc.ed.Doc.Leaves() {
					if leaf.Block.Kind == "math" {
						if name == "editing-selection" {
							a.doc.ed.SetSelection(leaf.Start, leaf.Start+len(`\int_0^\infty`))
						} else {
							a.doc.ed.SetSelection(leaf.End, leaf.End)
						}
						break
					}
				}
			}
			for range 3 {
				tt.Frame()
				tt.Advance(200 * time.Millisecond)
			}
			tt.Frame()
			savePNG(t, filepath.Join(dir, "math-"+name+".png"), tt)
		})
	}
}

func TestInlineMathSourceSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render the inline TeX source field")
	a, tt := newTestApp(t)
	tt.SetSize(790, 460)
	const formula = `\boxed{\begin{aligned}&\frac{1}{16m}\sum_{\substack{d\mid m\\d\text{ odd}}}\mu(d)\left[9^{h_d}-3+2\varepsilon 3^{h_d}\right.\\&\left.\quad+4m\left(5\cdot 3^{h_d-1}+\varepsilon-(6+2\varepsilon)3^{\lfloor(h_d-1)/2\rfloor}\right)\right],\qquad h_d=\frac{m}{d}\end{aligned}}`
	const md = "# 行内公式\n\n| 题号 | 公式 |\n| --- | --- |\n| 15 | $" + formula + "$ |\n\n表格里的行内公式。\n"
	if err := vault.Write(root(a), "Inline.md", md); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("Inline.md")
	tt.Frame()
	focusDocument(a, tt)
	for _, leaf := range a.doc.ed.Doc.Leaves() {
		if leaf.Block.Text() != "$"+formula+"$" {
			continue
		}
		for _, target := range []struct {
			name string
			pos  int
		}{{"start", leaf.Start + 1}, {"end", leaf.End - 1}} {
			a.doc.ed.SetSelection(target.pos, target.pos)
			tt.Frame()
			tt.Advance(450 * time.Millisecond)
			tt.Frame()
			savePNG(t, filepath.Join(dir, "inline-math-source-"+target.name+".png"), tt)
		}
		return
	}
	t.Fatal("missing inline formula")
}

func TestMermaidSourceSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render Mermaid preview and source activation")
	a, tt := newTestApp(t)
	tt.SetSize(1100, 650)
	const source = "# Mermaid\n\n```mermaid\nflowchart LR\n    A[预览] --> B[选中] --> C[编辑]\n```\n\n下方的正文不会在单击预览时跳动。\n"
	if err := vault.Write(root(a), "Mermaid.md", source); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("Mermaid.md")
	tt.Frame()
	bounds, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing writing surface")
	}
	ed := a.doc.ed
	for _, leaf := range ed.Doc.Leaves() {
		if leaf.Block.Language != "mermaid" {
			continue
		}
		preview, _, ok := ed.BoundsForRange(ui.TextInputRange{Start: leaf.Start, End: leaf.Start})
		if !ok {
			t.Fatal("missing Mermaid preview bounds")
		}
		x, y := bounds.X+preview.X+20, bounds.Y+preview.Y+10
		tt.ClickAt(x, y)
		tt.Move(bounds.X+4, y)
		tt.Advance(time.Second)
		savePNG(t, filepath.Join(dir, "mermaid-source-selected.png"), tt)
		tt.ClickAt(x, y)
		tt.Move(bounds.X+4, y)
		tt.Advance(350 * time.Millisecond)
		savePNG(t, filepath.Join(dir, "mermaid-source-open.png"), tt)
		return
	}
	t.Fatal("missing Mermaid block")
}

func TestBoldsymbolSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render bold matrix formulas")
	source, err := os.ReadFile("../editor/testdata/normal-distribution.md")
	if err != nil {
		t.Fatal(err)
	}
	source = append(source, []byte("\n$$\n"+`\sum_{i=1}^n x_i \quad \boldsymbol{\sum}_{i=1}^n x_i`+"\n$$\n\n$$\n"+
		`\lim_{x\to 0}\frac{\sin x}{x} \quad \boldsymbol{\lim}_{x\to 0}\frac{\sin x}{x}`+"\n$$\n\n$$\n"+
		`\int_0^\infty e^{-x}\,dx \quad \boldsymbol{\int}_0^\infty e^{-x}\,dx`+"\n$$\n")...)
	for _, name := range []string{"reading", "reading-dark", "editing", "narrow"} {
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.SetSize(1380, 820)
			if err := vault.Write(root(a), "Normal.md", string(source)); err != nil {
				t.Fatal(err)
			}
			a.refreshTree()
			a.open("Normal.md")
			if name == "reading-dark" {
				tt.SetDark(true)
			}
			if name == "narrow" {
				tt.SetSize(620, 820)
			}
			if name == "editing" {
				focusDocument(a, tt)
				for _, leaf := range a.doc.ed.Doc.Leaves() {
					if leaf.Block.Kind == "math" {
						a.doc.ed.SetSelection(leaf.End, leaf.End)
						break
					}
				}
			}
			for range 3 {
				tt.Frame()
				tt.Advance(200 * time.Millisecond)
			}
			tt.Frame()
			savePNG(t, filepath.Join(dir, "boldsymbol-"+name+".png"), tt)
		})
	}
}

func TestIssueFixesSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render issue verification snapshots")

	// 1. Issue #30: active row inline rename visibility in light & dark themes.
	for _, dark := range []bool{false, true} {
		mode := "light"
		if dark {
			mode = "dark"
		}
		a, tt := newTestApp(t)
		tt.SetSize(1100, 600)
		tt.SetDark(dark)
		if err := vault.Write(root(a), "从这里开始.md", "# 从这里开始\n\n欢迎使用 ArcMD。\n"); err != nil {
			t.Fatal(err)
		}
		a.refreshTree()
		a.open("从这里开始.md")
		tt.Frame()
		a.renameIn(a.state.ActiveSpace(), "从这里开始.md")
		for range 3 {
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
		}
		savePNG(t, filepath.Join(dir, "rename-"+mode+".png"), tt)
	}

	// 2. Issue #31 comment: \tag and \tag* equation numbering.
	{
		a, tt := newTestApp(t)
		tt.SetSize(1180, 680)
		md := "# 公式编号示例\n\n质能方程与欧拉恒等式：\n\n$$\nE = mc^2 \\tag{1}\n$$\n\n$$\ne^{i\\pi} + 1 = 0 \\tag*{[Euler]}\n$$\n\n多行对齐方程组：\n\n$$\n\\begin{align}\n\\nabla \\cdot \\mathbf{E} &= \\frac{\\rho}{\\varepsilon_0} \\tag{2.1} \\\\\n\\nabla \\times \\mathbf{B} &= \\mu_0 \\mathbf{J} + \\mu_0 \\varepsilon_0 \\frac{\\partial \\mathbf{E}}{\\partial t} \\tag{2.2}\n\\end{align}\n$$\n"
		if err := vault.Write(root(a), "Tags.md", md); err != nil {
			t.Fatal(err)
		}
		a.refreshTree()
		a.open("Tags.md")
		for range 3 {
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
		}
		savePNG(t, filepath.Join(dir, "math-tags.png"), tt)
	}

	// 3. Issue #29: complex multi-phase Mermaid sequence diagram inline & zoom preview.
	{
		a, tt := newTestApp(t)
		tt.SetSize(1280, 900)
		seqMD := "# 系统时序图\n\n```mermaid\nsequenceDiagram\n" +
			"  participant User as Client\n" +
			"  participant CoreSvc as CoreService\n" +
			"  participant Gateway as Gateway\n" +
			"  participant MQ as MessageQueue\n" +
			"  participant Worker as RemoteWorker\n\n" +
			"  rect rgb(200,250,200)\n" +
			"  note over User,CoreSvc: Authoring Phase\n" +
			"    User ->> CoreSvc: 1.1 Create item\n" +
			"    CoreSvc ->> CoreSvc: 1.2 Attach resources / configure parameters\n" +
			"    User ->> CoreSvc: 1.3 Save draft\n" +
			"    User ->> CoreSvc: 2.1 Submit for review\n" +
			"    alt Restricted pattern detected\n" +
			"      ScriptSvc ->> User: 2.2 Reject publication\n" +
			"    else Passed check\n" +
			"      CoreSvc ->> User: 2.3 Publish succeeded\n" +
			"    end\n" +
			"  end\n" +
			"  rect rgb(200,200,250)\n" +
			"    note over User,Worker: Testing Phase\n" +
			"    User ->> CoreSvc: 3.1 Trigger test run\n" +
			"    CoreSvc ->> Gateway: 3.2 RPC invoke\n" +
			"    Gateway ->> Worker: 3.3 HTTP request\n" +
			"    Worker -->> Worker: 3.4 Execute asynchronously\n" +
			"    Worker ->> Gateway: 3.5 RPC response\n" +
			"    Gateway ->> MQ: 3.6 Publish test result\n" +
			"    MQ -->> CoreSvc: 3.7 Consume message\n" +
			"    CoreSvc ->> CoreSvc: 3.8 Update test status\n" +
			"    CoreSvc ->> User: 3.9 View test result in monitor\n" +
			"  end\n" +
			"  rect rgb(134, 190, 220)\n" +
			"    note over User,CoreSvc: Release Phase\n" +
			"    User ->> CoreSvc: 4.1 Export bundle\n" +
			"    CoreSvc ->> User: 4.2 Download archive\n" +
			"    User ->> CoreSvc: 4.3 Import bundle to target environment\n" +
			"    CoreSvc ->> CoreSvc: 4.4 Parse, persist, and auto-publish\n" +
			"  end\n```\n"
		if err := vault.Write(root(a), "Sequence.md", seqMD); err != nil {
			t.Fatal(err)
		}
		a.refreshTree()
		a.open("Sequence.md")
		for range 3 {
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
		}
		savePNG(t, filepath.Join(dir, "mermaid-sequence.png"), tt)
	}

	// 4. Issue #89: Mermaid stateDiagram-v2 (light & dark themes + rich composite/notes).
	{
		issue89MD := "# 状态机\n\n```mermaid\nstateDiagram-v2\n" +
			"    [*] --> 已捕获原消息\n" +
			"    已捕获原消息 --> 媒体处理中\n" +
			"    媒体处理中 --> 已缓存: 校验通过\n" +
			"    媒体处理中 --> 缓存失败: 下载失败或内容不完整\n" +
			"    媒体处理中 --> 已撤回等待缓存: 撤回通知先到\n" +
			"    已撤回等待缓存 --> 单次补发: 缓存完成且连接仍有效\n" +
			"    已缓存 --> 单次补发: 随后收到撤回\n" +
			"    单次补发 --> [*]\n" +
			"    缓存失败 --> [*]\n```\n"
		for _, dark := range []bool{false, true} {
			mode := "light"
			if dark {
				mode = "dark"
			}
			a, tt := newTestApp(t)
			tt.SetSize(1180, 900)
			tt.SetDark(dark)
			if err := vault.Write(root(a), "State.md", issue89MD); err != nil {
				t.Fatal(err)
			}
			a.refreshTree()
			a.open("State.md")
			for range 3 {
				tt.Frame()
				tt.Advance(200 * time.Millisecond)
			}
			savePNG(t, filepath.Join(dir, "mermaid-state-"+mode+".png"), tt)
		}

		richMD := "# 复合状态与并发区域\n\n```mermaid\nstateDiagram-v2\n" +
			"    state if_ok <<choice>>\n" +
			"    state fork_work <<fork>>\n" +
			"    state join_work <<join>>\n" +
			"    [*] --> if_ok\n" +
			"    if_ok --> Active : 条件成立\n" +
			"    if_ok --> Failed : 校验失败\n" +
			"    state \"运行阶段\" as Active {\n" +
			"        [*] --> Running\n" +
			"        Running --> Paused : 暂停\n" +
			"        Paused --> Running : 恢复\n" +
			"        --\n" +
			"        [*] --> Syncing\n" +
			"        Syncing --> Synced : 完成\n" +
			"    }\n" +
			"    Failed : entry / 记录日志\n" +
			"    Failed : do / 清理缓存\n" +
			"    note right of Failed : 终态说明\n" +
			"    Active --> fork_work\n" +
			"    fork_work --> WorkerA\n" +
			"    fork_work --> WorkerB\n" +
			"    WorkerA --> join_work\n" +
			"    WorkerB --> join_work\n" +
			"    join_work --> [*]\n" +
			"    Failed --> [*]\n```\n"
		a, tt := newTestApp(t)
		tt.SetSize(1280, 1020)
		if err := vault.Write(root(a), "StateRich.md", richMD); err != nil {
			t.Fatal(err)
		}
		a.refreshTree()
		a.open("StateRich.md")
		for range 3 {
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
		}
		savePNG(t, filepath.Join(dir, "mermaid-state-rich.png"), tt)
	}
}
