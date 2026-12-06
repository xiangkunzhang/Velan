package home

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHomePageQuickActions(t *testing.T) {
	openedFile, openedQuickLib := false, false
	tt := ui.NewTester(func(c *ui.Context) {
		Page(c, 3, Actions{
			OnOpenFile: func() { openedFile = true },
			OnQuickLib: func() { openedQuickLib = true },
		})
	}, 960, 640)
	tt.Advance(1e9)

	if err := tt.Click("打开文件"); err != nil {
		t.Fatal(err)
	}
	if !openedFile {
		t.Fatal("expected OnOpenFile to be called")
	}
	if err := tt.Click("快速建库"); err != nil {
		t.Fatal(err)
	}
	if !openedQuickLib {
		t.Fatal("expected OnQuickLib to be called")
	}
}
