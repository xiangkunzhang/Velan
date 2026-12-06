package viewer

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/core"
)

func TestImageViewerZoomRotateAndNav(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})

	st := &State{
		Items: []core.Item{
			{Ref: core.ItemRef{Source: "local", Kind: core.KindImage, ID: "/1.png"}, Title: "1.png"},
			{Ref: core.ItemRef{Source: "local", Kind: core.KindImage, ID: "/2.png"}, Title: "2.png"},
		},
		Index: 0,
	}
	st.SetImage(img)

	nextCalled := false
	tt := ui.NewTester(func(c *ui.Context) {
		Page(c, st, Actions{
			OnNext: func() { nextCalled = true },
		})
	}, 800, 600)
	tt.Advance(1e9)

	if err := tt.Click("100%"); err != nil {
		t.Fatal(err)
	}
	if st.Zoom != 1 {
		t.Fatalf("Zoom = %v, want 1", st.Zoom)
	}
	if err := tt.Click("旋转 0°"); err != nil {
		t.Fatal(err)
	}
	if st.Rotation != 90 || st.Width != 100 || st.Height != 200 {
		t.Fatalf("after rotate: rot=%d size=%dx%d, want 90 100x200", st.Rotation, st.Width, st.Height)
	}
	if err := tt.Click("下一张"); err != nil {
		t.Fatal(err)
	}
	if !nextCalled {
		t.Fatal("expected OnNext to be called")
	}
}
