package markup_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/markup"
)

func TestMarkupHTML(t *testing.T) {
	m := &markup.Markup{
		Path:   "EPUB/c1.xhtml",
		Offset: 0,
		Length: 20,
		Nodes: []markup.Node{
			{
				Name:   "p",
				Offset: 0,
				Attributes: []markup.Attribute{
					{Name: "id", Value: `p"1`},
				},
				Children: []markup.Node{
					{Text: "Hello <world> & ", Offset: 0},
					{Name: "br", Offset: 16},
					{Name: "img", Offset: 16, Attributes: []markup.Attribute{{Name: "src", Value: "a.png"}}},
					{Name: "hr", Offset: 16},
					{Name: "col", Offset: 16},
					{Text: "end", Offset: 16},
				},
			},
		},
	}

	got := m.HTML()
	want := `<p id="p&#34;1"><span data-offset="0">Hello &lt;world&gt; &amp; </span><br><img src="a.png"><hr><col><span data-offset="16">end</span></p>`
	if got != want {
		t.Fatalf("HTML() =\n%s\nwant:\n%s", got, want)
	}
}

func TestShift(t *testing.T) {
	nodes := []markup.Node{
		{
			Name:   "div",
			Offset: 5,
			Children: []markup.Node{
				{Text: "abc", Offset: 5},
				{
					Name:   "em",
					Offset: 8,
					Children: []markup.Node{
						{Text: "def", Offset: 8},
					},
				},
			},
		},
	}

	markup.Shift(nodes, 100)

	if nodes[0].Offset != 105 {
		t.Fatalf("root offset = %d, want 105", nodes[0].Offset)
	}
	if nodes[0].Children[0].Offset != 105 {
		t.Fatalf("first child offset = %d, want 105", nodes[0].Children[0].Offset)
	}
	if nodes[0].Children[1].Offset != 108 {
		t.Fatalf("second child offset = %d, want 108", nodes[0].Children[1].Offset)
	}
	if nodes[0].Children[1].Children[0].Offset != 108 {
		t.Fatalf("nested child offset = %d, want 108", nodes[0].Children[1].Children[0].Offset)
	}
}
