package h

import (
	"strconv"
	"strings"
	"testing"

	"github.com/yogisalomo/goowee/core"
	"github.com/yogisalomo/goowee/internal/engine"
)

func TestElAppliesItemsInOrder(t *testing.T) {
	el := El("div", Class("foo"), ID("bar")).(*engine.ElementNode)
	if len(el.Attrs) != 2 {
		t.Fatalf("expected 2 attrs, got %d", len(el.Attrs))
	}
	if el.Attrs[0].Value != "foo" || el.Attrs[1].Name != "id" {
		t.Fatalf("unexpected attrs: %v", el.Attrs)
	}
}

func TestNilItemsSkipped(t *testing.T) {
	el := El("div", nil, Class("foo"), nil).(*engine.ElementNode)
	if len(el.Attrs) != 1 {
		t.Fatalf("expected 1 attr, got %d", len(el.Attrs))
	}
}

func TestTypedNilNodeItemSkipped(t *testing.T) {
	el := El("div", (*engine.ElementNode)(nil)).(*engine.ElementNode)
	if len(el.Children) != 0 {
		t.Fatal("expected no children for typed nil")
	}
}

func TestClassConcatenation(t *testing.T) {
	el := El("div", Class("foo"), Class("bar")).(*engine.ElementNode)
	if len(el.Attrs) != 1 {
		t.Fatalf("expected 1 attr, got %d", len(el.Attrs))
	}
	if el.Attrs[0].Value != "foo bar" {
		t.Fatalf("expected 'foo bar', got %q", el.Attrs[0].Value)
	}
}

func TestTransition(t *testing.T) {
	el := El("div", Transition("fade")).(*engine.ElementNode)
	if el.Transition != "fade" {
		t.Fatalf("Transition field = %q", el.Transition)
	}
	if got := attrValue(el, "data-goowee-transition"); got != "fade" {
		t.Fatalf("data-goowee-transition = %q", got)
	}
	if got := El("div", Transition("")).(*engine.ElementNode).Transition; got != "" {
		t.Fatalf("empty Transition = %q", got)
	}
}

func attrValue(el *engine.ElementNode, name string) string {
	for _, a := range el.Attrs {
		if a.Name == name {
			return a.Value
		}
	}
	return ""
}

func TestIfElseMapGroup(t *testing.T) {
	el := El("div",
		If(true, Class("yes")),
		If(false, Class("no")),
		IfElse(true, Class("a"), Class("b")),
	).(*engine.ElementNode)
	if len(el.Attrs) != 1 {
		t.Fatalf("expected 1 attr (class concatenation), got %d", len(el.Attrs))
	}
	if el.Attrs[0].Value != "yes a" {
		t.Fatalf("expected 'yes a', got %q", el.Attrs[0].Value)
	}

	items := Map([]int{1, 2, 3}, func(i int) core.Item { return Attr(strconv.Itoa(i), "v") })
	el2 := El("div", items).(*engine.ElementNode)
	if len(el2.Attrs) != 3 {
		t.Fatalf("expected 3 attrs from Map, got %d", len(el2.Attrs))
	}

	el3 := El("div", Group(Attr("x", "a"), Attr("y", "b"))).(*engine.ElementNode)
	if len(el3.Attrs) != 2 {
		t.Fatalf("expected 2 attrs from Group, got %d", len(el3.Attrs))
	}
}

func TestTextfStatic(t *testing.T) {
	n := Textf("hello %s", "world")
	tn, ok := n.(*engine.TextNode)
	if !ok {
		t.Fatalf("expected *engine.TextNode, got %T", n)
	}
	if tn.Value != "hello world" {
		t.Fatalf("expected 'hello world', got %v", tn.Value)
	}
}

func TestTextfReactive(t *testing.T) {
	sig := core.NewSignal(42)
	args := []any{sig}
	n := Textf("Count: %d", args...)
	tn, ok := n.(*engine.TextNode)
	if !ok {
		t.Fatalf("expected *engine.TextNode, got %T", n)
	}
	if _, ok := tn.Value.(core.SignalAccessor); !ok {
		t.Fatalf("expected SignalAccessor, got %T", tn.Value)
	}
}

func TestOnSubmitForcesPreventDefault(t *testing.T) {
	item := OnSubmit(func(vals map[string]string) {})
	el := El("form", item).(*engine.ElementNode)
	if len(el.Handlers) != 1 {
		t.Fatal("expected 1 handler")
	}
	if !el.Handlers[0].Options.PreventDefault {
		t.Fatal("OnSubmit should force PreventDefault")
	}
}

func TestDiv(t *testing.T) {
	el := Div(Class("test"), Text("hello")).(*engine.ElementNode)
	if el.Tag != "div" {
		t.Fatalf("expected div, got %s", el.Tag)
	}
	if len(el.Attrs) != 1 || el.Attrs[0].Value != "test" {
		t.Fatal("expected class attr")
	}
}

func TestButton(t *testing.T) {
	el := Button(OnClick(func() {}), Text("click")).(*engine.ElementNode)
	if el.Tag != "button" {
		t.Fatalf("expected button, got %s", el.Tag)
	}
	if len(el.Handlers) != 1 {
		t.Fatal("expected 1 handler")
	}
}

func TestInput(t *testing.T) {
	el := Input(Type("text"), Name("email")).(*engine.ElementNode)
	if el.Tag != "input" {
		t.Fatalf("expected input, got %s", el.Tag)
	}
}

func TestFragment(t *testing.T) {
	f := Fragment(Text("a"), Text("b")).(*engine.FragmentNode)
	if len(f.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(f.Children))
	}
}

// #105: Empty is the node that renders nothing, usable where a core.Node is
// returned (Group is an Item, not a Node).
func TestEmpty(t *testing.T) {
	var n core.Node = Empty()
	f, ok := n.(*engine.FragmentNode)
	if !ok || len(f.Children) != 0 {
		t.Fatalf("Empty() = %#v, want a fragment with no children", n)
	}
	if el := Div(Empty(), Text("x")).(*engine.ElementNode); len(engine.FlatTree(el).(*engine.ElementNode).Children) != 1 {
		t.Fatalf("Div(Empty(), Text(\"x\")) children: %v, want just the text", el.Children)
	}
}

func TestTextS(t *testing.T) {
	sig := core.NewSignal("hello")
	tn := TextS(sig).(*engine.TextNode)
	if tn.Value != sig {
		t.Fatal("expected signal value in text node")
	}
}

func TestEventListenerOptions(t *testing.T) {
	item := OnClick(func() {}, PreventDefault(), StopPropagation())
	el := El("button", item).(*engine.ElementNode)
	if len(el.Handlers) != 1 {
		t.Fatal("expected 1 handler")
	}
	if !el.Handlers[0].Options.PreventDefault {
		t.Fatal("expected PreventDefault")
	}
	if !el.Handlers[0].Options.StopPropagation {
		t.Fatal("expected StopPropagation")
	}
}

func TestKey(t *testing.T) {
	el := El("div", Key("mykey")).(*engine.ElementNode)
	if el.Key != "mykey" {
		t.Fatalf("expected key 'mykey', got %v", el.Key)
	}
}

func TestBindValue(t *testing.T) {
	sig := core.NewSignal("")
	item := BindValue(sig)
	el := El("input", item).(*engine.ElementNode)
	if len(el.Binds) != 1 {
		t.Fatal("expected 1 bind for value")
	}
	if len(el.Handlers) != 1 {
		t.Fatal("expected 1 handler for input event")
	}
}

func TestBindChecked(t *testing.T) {
	sig := core.NewSignal(false)
	item := BindChecked(sig)
	el := El("input", item).(*engine.ElementNode)
	if len(el.Binds) != 1 {
		t.Fatal("expected 1 bind for checked")
	}
	if len(el.Handlers) != 1 {
		t.Fatal("expected 1 handler for input event")
	}
}

func TestAttrDataAria(t *testing.T) {
	el := El("div", Data("foo", "bar"), Aria("label", "test")).(*engine.ElementNode)
	if len(el.Attrs) != 2 {
		t.Fatalf("expected 2 attrs, got %d", len(el.Attrs))
	}
	if el.Attrs[0].Name != "data-foo" || el.Attrs[0].Value != "bar" {
		t.Fatalf("unexpected data attr: %v", el.Attrs[0])
	}
	if el.Attrs[1].Name != "aria-label" || el.Attrs[1].Value != "test" {
		t.Fatalf("unexpected aria attr: %v", el.Attrs[1])
	}
}

func TestIntAttrs(t *testing.T) {
	el := El("div", Rows(5), Cols(3)).(*engine.ElementNode)
	if el.Attrs[0].Value != "5" || el.Attrs[1].Value != "3" {
		t.Fatalf("expected stringified ints, got %v", el.Attrs)
	}
}

func TestPropBool(t *testing.T) {
	el := El("input", Disabled(true), Checked(false)).(*engine.ElementNode)
	if len(el.Props) != 2 {
		t.Fatalf("expected 2 props, got %d", len(el.Props))
	}
	if el.Props[0].Value != true || el.Props[1].Value != false {
		t.Fatalf("unexpected prop values: %v", el.Props)
	}
}

func TestOnClickE(t *testing.T) {
	var called bool
	item := OnClickE(func(e core.EventData) { called = true })
	el := El("button", item).(*engine.ElementNode)
	r := core.NewSignal(0)
	el.Handlers[0].Fn(core.EventData{Data: map[string]any{}})
	if !called {
		t.Fatal("OnClickE handler should have been called")
	}
	_ = r
}

func TestOnScroll(t *testing.T) {
	var st float64
	item := OnScroll(func(scrollTop float64) { st = scrollTop })
	el := El("div", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{Data: map[string]any{"scrollTop": 100.0}})
	if st != 100.0 {
		t.Fatalf("expected 100, got %f", st)
	}
}

func TestInputElement(t *testing.T) {
	if Input().(*engine.ElementNode).Tag != "input" {
		t.Fatal("Input should create input element")
	}
}

func TestBrElement(t *testing.T) {
	if Br().(*engine.ElementNode).Tag != "br" {
		t.Fatal("Br should create br element")
	}
}

func TestPWithText(t *testing.T) {
	el := P(Text("hello")).(*engine.ElementNode)
	if len(el.Children) != 1 {
		t.Fatal("expected 1 child")
	}
}

func TestAWithHref(t *testing.T) {
	el := A(Href("/test"), Text("link")).(*engine.ElementNode)
	if el.Tag != "a" {
		t.Fatal("expected a tag")
	}
	if len(el.Attrs) == 0 || el.Attrs[0].Value != "/test" {
		t.Fatalf("expected href /test, got %v", el.Attrs)
	}
}

func TestTableElements(t *testing.T) {
	table := Table(
		Thead(Tr(Th(Text("h")))),
		Tbody(Tr(Td(Text("d")))),
		Tfoot(Tr(Td(Text("f")))),
	).(*engine.ElementNode)
	if table.Tag != "table" {
		t.Fatal("expected table")
	}
	if len(table.Children) != 3 {
		t.Fatalf("expected 3 children (thead, tbody, tfoot), got %d", len(table.Children))
	}
}

func TestFormElements(t *testing.T) {
	form := Form(
		Label(Text("Name"), Input(Type("text"), Name("name"))),
		Select(
			Option(Value("a"), Text("A")),
			Option(Value("b"), Text("B")),
		),
		Textarea(Placeholder("bio")),
		Button(Text("Submit")),
	).(*engine.ElementNode)
	if form.Tag != "form" {
		t.Fatal("expected form")
	}
	if len(form.Children) != 4 {
		t.Fatalf("expected 4 children, got %d", len(form.Children))
	}
}

func TestSemanticElements(t *testing.T) {
	_ = Nav(Class("nav"))
	_ = Main()
	_ = Section()
	_ = Article()
	_ = Aside()
	_ = Header()
	_ = Footer()
}

func TestListElements(t *testing.T) {
	ul := Ul(
		Li(Text("a")),
		Li(Text("b")),
	).(*engine.ElementNode)
	if ul.Tag != "ul" {
		t.Fatal("expected ul")
	}
	if len(ul.Children) != 2 {
		t.Fatalf("expected 2 lis, got %d", len(ul.Children))
	}
}

func TestHeadingElements(t *testing.T) {
	for _, fn := range []func(...core.Item) core.Node{H1, H2, H3, H4, H5, H6} {
		el := fn(Text("heading")).(*engine.ElementNode)
		if strings.HasPrefix(el.Tag, "h") {
			continue
		}
		t.Fatalf("expected heading tag, got %s", el.Tag)
	}
}

func TestMediaElements(t *testing.T) {
	_ = Img(Src("pic.jpg"), Alt("a picture"))
	_ = Video(Source(Src("vid.mp4")))
	_ = Audio(Source(Src("aud.mp3")))
}

func TestMiscElements(t *testing.T) {
	_ = Code(Text("code"))
	_ = Pre(Text("pre"))
	_ = Blockquote(Text("quote"))
	_ = Strong(Text("bold"))
	_ = Em(Text("italic"))
	_ = Hr()
	_ = Br()
}

func TestAttrsOverride(t *testing.T) {
	el := El("div", ID("first"), ID("second")).(*engine.ElementNode)
	if len(el.Attrs) != 1 {
		t.Fatalf("expected 1 attr after override, got %d", len(el.Attrs))
	}
	if el.Attrs[0].Value != "second" {
		t.Fatalf("expected 'second', got %q", el.Attrs[0].Value)
	}
}

func TestPropValue(t *testing.T) {
	el := El("input", Value("test")).(*engine.ElementNode)
	if len(el.Props) != 1 || el.Props[0].Value != "test" {
		t.Fatalf("expected value prop 'test', got %v", el.Props)
	}
}

func TestStyleS(t *testing.T) {
	sig := core.NewSignal("color:red")
	el := El("div", StyleS(sig)).(*engine.ElementNode)
	if len(el.Binds) != 1 || el.Binds[0].Name != "style" {
		t.Fatalf("expected bind for style, got %v", el.Binds)
	}
}

func TestClassS(t *testing.T) {
	sig := core.NewSignal("foo")
	el := El("div", ClassS(sig)).(*engine.ElementNode)
	if len(el.Binds) != 1 || el.Binds[0].Target != engine.BindToAttrText {
		t.Fatalf("expected text attr bind for class, got %v", el.Binds)
	}
}

func TestHrefS(t *testing.T) {
	sig := core.NewSignal("/test")
	el := El("a", HrefS(sig)).(*engine.ElementNode)
	if len(el.Binds) != 1 || el.Binds[0].Name != "href" {
		t.Fatalf("expected bind for href, got %v", el.Binds)
	}
}

func TestBindProp(t *testing.T) {
	sig := core.NewSignal("val")
	el := El("input", BindProp("value", sig)).(*engine.ElementNode)
	if len(el.Binds) != 1 || el.Binds[0].Target != engine.BindToProp {
		t.Fatalf("expected prop bind, got %v", el.Binds)
	}
}

func TestBindAttr(t *testing.T) {
	sig := core.NewSignal("val")
	el := El("div", BindAttr("title", sig)).(*engine.ElementNode)
	if len(el.Binds) != 1 || el.Binds[0].Target != engine.BindToAttrText {
		t.Fatalf("expected text attr bind, got %v", el.Binds)
	}
	el = El("div", AttrS("title", sig)).(*engine.ElementNode)
	if len(el.Binds) != 1 || el.Binds[0].Target != engine.BindToAttr {
		t.Fatalf("expected bool-removing attr bind, got %v", el.Binds)
	}
}

func TestMapEmpty(t *testing.T) {
	el := El("div", Map([]int{}, func(i int) core.Item { return Class("x") })).(*engine.ElementNode)
	if len(el.Attrs) != 0 {
		t.Fatal("expected no attrs from empty map")
	}
}

func TestPropGeneral(t *testing.T) {
	el := El("div", Prop("foo", 42)).(*engine.ElementNode)
	if len(el.Props) != 1 || el.Props[0].Value != 42 {
		t.Fatalf("expected prop foo=42, got %v", el.Props)
	}
}

func TestOnInput(t *testing.T) {
	var val string
	item := OnInput(func(value string) { val = value })
	el := El("input", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{Data: map[string]any{"value": "hello"}})
	if val != "hello" {
		t.Fatalf("expected 'hello', got %q", val)
	}
}

func TestOnChange(t *testing.T) {
	var val string
	item := OnChange(func(value string) { val = value })
	el := El("input", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{Data: map[string]any{"value": "changed"}})
	if val != "changed" {
		t.Fatalf("expected 'changed', got %q", val)
	}
}

func TestOnKeyDown(t *testing.T) {
	var key string
	item := OnKeyDown(func(k string) { key = k })
	el := El("input", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{Data: map[string]any{"key": "Enter"}})
	if key != "Enter" {
		t.Fatalf("expected 'Enter', got %q", key)
	}
}

func TestOnFocus(t *testing.T) {
	var called bool
	item := OnFocus(func() { called = true })
	el := El("input", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{})
	if !called {
		t.Fatal("expected focus handler to be called")
	}
}

func TestOnBlur(t *testing.T) {
	var called bool
	item := OnBlur(func() { called = true })
	el := El("input", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{})
	if !called {
		t.Fatal("expected blur handler to be called")
	}
}

func TestValueS(t *testing.T) {
	sig := core.NewSignal("hello")
	el := El("input", ValueS(sig)).(*engine.ElementNode)
	if len(el.Binds) != 1 || el.Binds[0].Name != "value" {
		t.Fatalf("expected bind for value, got %v", el.Binds)
	}
	if el.Binds[0].Target != engine.BindToProp {
		t.Fatal("expected BindToProp for value")
	}
}

func TestCheckedS(t *testing.T) {
	sig := core.NewSignal(true)
	el := El("input", CheckedS(sig)).(*engine.ElementNode)
	if len(el.Binds) != 1 || el.Binds[0].Name != "checked" {
		t.Fatalf("expected bind for checked, got %v", el.Binds)
	}
}

func TestDisabledS(t *testing.T) {
	sig := core.NewSignal(true)
	el := El("button", DisabledS(sig)).(*engine.ElementNode)
	if len(el.Binds) != 1 || el.Binds[0].Name != "disabled" {
		t.Fatalf("expected bind for disabled, got %v", el.Binds)
	}
}

func TestShowTogglesSubtree(t *testing.T) {
	show := core.NewSignal(true)
	seen := false
	n := Show(show, func() core.Node {
		seen = true
		return Text("visible")
	})
	scope, ok := n.(*engine.ScopeNode)
	if !ok {
		t.Fatalf("expected *engine.ScopeNode, got %T", n)
	}
	scope.Render()
	if !seen {
		t.Fatal("expected then to be called when true")
	}

	show.Set(false)
	scope.Render()
	_ = n
}

func TestShowWhenDerivesCondition(t *testing.T) {
	count := core.NewSignal(0)
	calls := 0
	n := ShowWhen(count, func(c int) bool { return c > 1 }, func() core.Node {
		calls++
		return Text("big")
	})
	scope, ok := n.(*engine.ScopeNode)
	if !ok {
		t.Fatalf("expected *engine.ScopeNode, got %T", n)
	}
	scope.Render()
	if calls != 0 {
		t.Fatalf("then ran with count 0: %d", calls)
	}
	count.Set(2)
	scope.Render()
	if calls != 1 {
		t.Fatalf("then should run once when count becomes 2: %d", calls)
	}
	count.Set(0)
	scope.Render()
	count.Set(3)
	scope.Render()
	if calls != 2 {
		t.Fatalf("then should run again after hiding and showing: %d", calls)
	}
}

func TestShowElseBranches(t *testing.T) {
	cond := core.NewSignal(true)
	var thenCalled, elseCalled bool
	n := ShowElse(cond,
		func() core.Node { thenCalled = true; return Text("t") },
		func() core.Node { elseCalled = true; return Text("e") },
	)
	scope, ok := n.(*engine.ScopeNode)
	if !ok {
		t.Fatalf("expected *engine.ScopeNode, got %T", n)
	}
	scope.Render()
	if !thenCalled || elseCalled {
		t.Fatalf("expected then called=true, else=false, got then=%v else=%v", thenCalled, elseCalled)
	}

	cond.Set(false)
	thenCalled, elseCalled = false, false
	scope.Render()
	if thenCalled || !elseCalled {
		t.Fatalf("expected then=false, else=true when cond=false, got then=%v else=%v", thenCalled, elseCalled)
	}
}

func TestSwitchSelectsCaseAndDefault(t *testing.T) {
	sig := core.NewSignal(1)
	var matched int
	n := Switch(sig, map[int]func() core.Node{
		1: func() core.Node { matched = 1; return Text("one") },
		2: func() core.Node { matched = 2; return Text("two") },
	}, func() core.Node { matched = -1; return Text("default") })
	scope, ok := n.(*engine.ScopeNode)
	if !ok {
		t.Fatalf("expected *engine.ScopeNode, got %T", n)
	}
	scope.Render()
	if matched != 1 {
		t.Fatalf("expected case 1 to match, got %d", matched)
	}

	sig.Set(3)
	matched = 0
	scope.Render()
	if matched != -1 {
		t.Fatalf("expected default (-1), got %d", matched)
	}
}

func TestForRendersKeyedChildren(t *testing.T) {
	items := core.NewSignal([]string{"a", "b", "c"})
	fn := For(items, func(s string) string { return s }, func(s string) core.Node {
		return &engine.ElementNode{Tag: "span"}
	})
	scope, ok := fn.(*engine.ScopeNode)
	if !ok {
		t.Fatalf("expected *engine.ScopeNode, got %T", fn)
	}
	inner := scope.Render()
	frag, ok := inner.(*engine.FragmentNode)
	if !ok {
		t.Fatalf("expected *engine.FragmentNode, got %T", inner)
	}
	if len(frag.Children) != 3 {
		t.Fatalf("expected 3 children, got %d", len(frag.Children))
	}
	for _, c := range frag.Children {
		el, ok := c.(*engine.ElementNode)
		if !ok {
			t.Fatalf("expected *engine.ElementNode, got %T", c)
		}
		if el.Key == nil {
			t.Fatal("expected non-nil Key on For children")
		}
	}
}

func TestAriaHidden(t *testing.T) {
	el := El("div", AriaHidden(true)).(*engine.ElementNode)
	if len(el.Attrs) != 1 || el.Attrs[0].Name != "aria-hidden" || el.Attrs[0].Value != "true" {
		t.Fatalf("unexpected aria-hidden: %v", el.Attrs)
	}
}

func TestAriaExpanded(t *testing.T) {
	el := El("button", AriaExpanded(false)).(*engine.ElementNode)
	if len(el.Attrs) != 1 || el.Attrs[0].Value != "false" {
		t.Fatalf("unexpected aria-expanded: %v", el.Attrs)
	}
}

func TestAriaCurrent(t *testing.T) {
	el := El("a", AriaCurrent("page")).(*engine.ElementNode)
	if len(el.Attrs) != 1 || el.Attrs[0].Name != "aria-current" || el.Attrs[0].Value != "page" {
		t.Fatalf("unexpected aria-current: %v", el.Attrs)
	}
}

func TestAriaDescribedBy(t *testing.T) {
	el := El("input", AriaDescribedBy("desc-id")).(*engine.ElementNode)
	if el.Attrs[0].Value != "desc-id" {
		t.Fatalf("expected aria-describedby=desc-id, got %v", el.Attrs[0])
	}
}

func TestAriaLabelledBy(t *testing.T) {
	el := El("div", AriaLabelledBy("label-id")).(*engine.ElementNode)
	if el.Attrs[0].Name != "aria-labelledby" {
		t.Fatalf("expected aria-labelledby, got %v", el.Attrs[0])
	}
}

func TestAriaControls(t *testing.T) {
	el := El("button", AriaControls("panel-1")).(*engine.ElementNode)
	if el.Attrs[0].Value != "panel-1" {
		t.Fatalf("expected aria-controls, got %v", el.Attrs[0])
	}
}

func TestAriaPressed(t *testing.T) {
	el := El("button", AriaPressed(true)).(*engine.ElementNode)
	if el.Attrs[0].Name != "aria-pressed" || el.Attrs[0].Value != "true" {
		t.Fatalf("unexpected aria-pressed: %v", el.Attrs)
	}
}

func TestAriaSelected(t *testing.T) {
	el := El("option", AriaSelected(true)).(*engine.ElementNode)
	if el.Attrs[0].Name != "aria-selected" || el.Attrs[0].Value != "true" {
		t.Fatalf("unexpected aria-selected: %v", el.Attrs)
	}
}

func TestAriaInvalid(t *testing.T) {
	el := El("input", AriaInvalid(true)).(*engine.ElementNode)
	if el.Attrs[0].Name != "aria-invalid" || el.Attrs[0].Value != "true" {
		t.Fatalf("unexpected aria-invalid: %v", el.Attrs)
	}
}

func TestAriaRequired(t *testing.T) {
	el := El("input", AriaRequired(true)).(*engine.ElementNode)
	if el.Attrs[0].Name != "aria-required" || el.Attrs[0].Value != "true" {
		t.Fatalf("unexpected aria-required: %v", el.Attrs)
	}
}

func TestAriaModal(t *testing.T) {
	el := El("div", AriaModal(true)).(*engine.ElementNode)
	if el.Attrs[0].Name != "aria-modal" || el.Attrs[0].Value != "true" {
		t.Fatalf("unexpected aria-modal: %v", el.Attrs)
	}
}

func TestAriaLive(t *testing.T) {
	el := El("div", AriaLive("polite")).(*engine.ElementNode)
	if el.Attrs[0].Name != "aria-live" || el.Attrs[0].Value != "polite" {
		t.Fatalf("unexpected aria-live: %v", el.Attrs)
	}
}

func TestAriaAtomic(t *testing.T) {
	el := El("div", AriaAtomic(true)).(*engine.ElementNode)
	if el.Attrs[0].Name != "aria-atomic" || el.Attrs[0].Value != "true" {
		t.Fatalf("unexpected aria-atomic: %v", el.Attrs)
	}
}

func TestAriaBusy(t *testing.T) {
	el := El("div", AriaBusy(true)).(*engine.ElementNode)
	if el.Attrs[0].Name != "aria-busy" || el.Attrs[0].Value != "true" {
		t.Fatalf("unexpected aria-busy: %v", el.Attrs)
	}
}

func TestAriaHaspopup(t *testing.T) {
	el := El("button", AriaHaspopup("menu")).(*engine.ElementNode)
	if el.Attrs[0].Name != "aria-haspopup" || el.Attrs[0].Value != "menu" {
		t.Fatalf("unexpected aria-haspopup: %v", el.Attrs)
	}
}

func TestAutoFocus(t *testing.T) {
	el := El("input", AutoFocus(true)).(*engine.ElementNode)
	if len(el.Props) != 1 || el.Props[0].Name != "autofocus" {
		t.Fatalf("expected autofocus prop, got %v", el.Props)
	}
}

func TestBindSelect(t *testing.T) {
	sig := core.NewSignal("b")
	item := BindSelect(sig)
	el := El("select",
		Option(Value("a"), Text("A")),
		Option(Value("b"), Text("B")),
		item,
	).(*engine.ElementNode)
	if len(el.Binds) != 1 || el.Binds[0].Name != "value" {
		t.Fatalf("expected value bind, got %v", el.Binds)
	}
	if len(el.Handlers) != 1 || el.Handlers[0].Event != "change" {
		t.Fatalf("expected change handler, got %v", el.Handlers)
	}
}

func TestBindValueLazy(t *testing.T) {
	sig := core.NewSignal("")
	item := BindValueLazy(sig)
	el := El("input", item).(*engine.ElementNode)
	if len(el.Handlers) != 1 || el.Handlers[0].Event != "change" {
		t.Fatalf("expected change handler for lazy bind, got %v", el.Handlers)
	}
}

func TestOnReset(t *testing.T) {
	var called bool
	item := OnReset(func() { called = true })
	el := El("form", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{})
	if !called {
		t.Fatal("expected reset handler to be called")
	}
}

func TestOnInvalid(t *testing.T) {
	var called bool
	item := OnInvalid(func() { called = true })
	el := El("input", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{})
	if !called {
		t.Fatal("expected invalid handler to be called")
	}
}

func TestOnPaste(t *testing.T) {
	var val string
	item := OnPaste(func(value string) { val = value })
	el := El("input", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{Data: map[string]any{"value": "pasted"}})
	if val != "pasted" {
		t.Fatalf("expected 'pasted', got %q", val)
	}
}

func TestOnCut(t *testing.T) {
	var val string
	item := OnCut(func(value string) { val = value })
	el := El("input", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{Data: map[string]any{"value": "cut"}})
	if val != "cut" {
		t.Fatalf("expected 'cut', got %q", val)
	}
}

func TestOnCopy(t *testing.T) {
	var val string
	item := OnCopy(func(value string) { val = value })
	el := El("input", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{Data: map[string]any{"value": "copied"}})
	if val != "copied" {
		t.Fatalf("expected 'copied', got %q", val)
	}
}

func TestOnFocusIn(t *testing.T) {
	var called bool
	item := OnFocusIn(func() { called = true })
	el := El("input", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{})
	if !called {
		t.Fatal("expected focusin handler to be called")
	}
}

func TestOnFocusOut(t *testing.T) {
	var called bool
	item := OnFocusOut(func() { called = true })
	el := El("input", item).(*engine.ElementNode)
	el.Handlers[0].Fn(core.EventData{})
	if !called {
		t.Fatal("expected focusout handler to be called")
	}
}

func TestSelectOnFocusOption(t *testing.T) {
	item := OnFocus(func() {}, SelectOnFocus())
	el := El("input", item).(*engine.ElementNode)
	if len(el.Handlers) != 1 {
		t.Fatal("expected 1 handler")
	}
	if !el.Handlers[0].Options.SelectOnFocus {
		t.Fatal("expected SelectOnFocus to be set on handler options")
	}
}

func TestSelectOnFocusWithInput(t *testing.T) {
	// Integration: OnInput already works; verify SelectOnFocus applies to a
	// focus handler on an input element.
	el := Input(
		OnFocus(func() {}, SelectOnFocus()),
	).(*engine.ElementNode)
	if len(el.Handlers) != 1 || el.Handlers[0].Event != "focus" {
		t.Fatalf("expected focus handler, got %v", el.Handlers)
	}
	if !el.Handlers[0].Options.SelectOnFocus {
		t.Fatal("expected SelectOnFocus option on focus handler")
	}
}

func TestForNilAndEmptyLists(t *testing.T) {
	items := core.NewSignal([]string{})
	fn := For(items, func(s string) string { return s }, func(s string) core.Node {
		return &engine.ElementNode{Tag: "span"}
	})
	scope, ok := fn.(*engine.ScopeNode)
	if !ok {
		t.Fatalf("expected *engine.ScopeNode, got %T", fn)
	}
	inner := scope.Render()
	frag, ok := inner.(*engine.FragmentNode)
	if !ok {
		t.Fatalf("expected *engine.FragmentNode, got %T", inner)
	}
	if len(frag.Children) != 0 {
		t.Fatalf("expected 0 children for empty list, got %d", len(frag.Children))
	}
}
