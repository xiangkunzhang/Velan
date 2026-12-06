package detail

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/imageloader"
)

// render draws the detail page with the given state and returns the tester.
func render(t *testing.T, st *State, act Actions) *ui.Tester {
	t.Helper()
	img := imageloader.New(t.TempDir(), func(func()) {})
	tt := ui.NewTester(func(c *ui.Context) {
		Page(c, st, img, false, 0, act)
	}, 1180, 900)
	tt.Advance(1e9)
	return tt
}

func baseState() *State {
	return &State{
		Item: core.Item{
			Ref:   core.ItemRef{Source: "online:hongguo", Kind: core.KindSeries, ID: "s1"},
			Title: "测试短剧",
		},
		Detail: &core.Detail{
			Item: core.Item{Title: "测试短剧", Subtitle: "共 2 集"},
			Episodes: []core.Item{
				{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindEpisode, ID: "v1"}, Title: "第 1 集", Index: 1, Playable: true},
				{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindEpisode, ID: "v2"}, Title: "第 2 集", Index: 2, Playable: true},
			},
		},
	}
}

// TestDetailCommentsEmptyState checks that a series without reviews says so
// instead of showing an empty block.
func TestDetailCommentsEmptyState(t *testing.T) {
	st := baseState()
	tt := render(t, st, Actions{})
	if !tt.HasText("剧集评论") {
		t.Fatalf("comments section missing: %v", tt.Texts())
	}
	if !tt.HasText("暂无评论") {
		t.Fatalf("empty state missing: %v", tt.Texts())
	}
}

// TestDetailCommentsLoadingState checks the loading state of the block.
func TestDetailCommentsLoadingState(t *testing.T) {
	st := baseState()
	st.CommentsLoading = true
	tt := render(t, st, Actions{})
	if !tt.HasText("正在加载评论") {
		t.Fatalf("loading state missing: %v", tt.Texts())
	}
}

// TestDetailCommentsErrorState checks that a failure is shown instead of an
// empty list - "no comments" and "could not load" must not look alike.
func TestDetailCommentsErrorState(t *testing.T) {
	st := baseState()
	st.CommentsErr = "该平台暂不支持评论"
	tt := render(t, st, Actions{})
	if !tt.HasText("该平台暂不支持评论") {
		t.Fatalf("error state missing: %v", tt.Texts())
	}
	if tt.HasText("暂无评论") {
		t.Fatalf("an error must not look like an empty list: %v", tt.Texts())
	}
}

// TestDetailCommentsWithData checks that reviews, likes and the load more
// button are rendered.
func TestDetailCommentsWithData(t *testing.T) {
	st := baseState()
	st.Comments = core.ReviewPage{
		Items: []core.Review{
			{ID: "c1", Author: "小明", Content: "这部剧真好看", Likes: 12, TimeText: "2026-11-30"},
			{ID: "c2", Author: "小红", Content: "第二评论", Likes: 3, TimeText: "2026-11-29"},
		},
		HasMore: true,
		Total:   30,
		Source:  "app",
	}
	st.CommentsMore = true
	tt := render(t, st, Actions{})
	if !tt.HasText("剧集评论") {
		t.Fatalf("comments section missing: %v", tt.Texts())
	}
	if !tt.HasText("小明") || !tt.HasText("这部剧真好看") {
		t.Fatalf("review content missing: %v", tt.Texts())
	}
	if !tt.HasText("赞 12") {
		t.Fatalf("like count missing: %v", tt.Texts())
	}
	if !tt.HasText("加载更多评论") {
		t.Fatalf("load more button missing: %v", tt.Texts())
	}
}

// TestDetailCommentsLimitedNotice checks that a degraded (website preview)
// result is marked as truncated.
func TestDetailCommentsLimitedNotice(t *testing.T) {
	st := baseState()
	st.Comments = core.ReviewPage{
		Items:   []core.Review{{ID: "c1", Author: "小明", Content: "内容"}},
		Source:  "public",
		Limited: true,
	}
	tt := render(t, st, Actions{})
	if !tt.HasText("评论来自官网预览，数据已截断") {
		t.Fatalf("degradation notice missing: %v", tt.Texts())
	}
}

// TestDetailCommentsRepliesToggle checks that replies stay collapsed until
// the user opens them, and that the toggle action fires.
func TestDetailCommentsRepliesToggle(t *testing.T) {
	st := baseState()
	st.Comments = core.ReviewPage{
		Items: []core.Review{{
			ID:      "c1",
			Author:  "小明",
			Content: "主评论",
			Replies: []core.Review{{ID: "r1", Author: "路人", Content: "回复内容"}},
		}},
	}
	var toggled string
	tt := render(t, st, Actions{OnToggleReplies: func(id string) { toggled = id }})
	if tt.HasText("回复内容") {
		t.Fatalf("replies must stay collapsed: %v", tt.Texts())
	}
	if !tt.HasText("展开 1 条回复") {
		t.Fatalf("reply toggle missing: %v", tt.Texts())
	}
	if err := tt.Click("展开 1 条回复"); err != nil {
		t.Fatal(err)
	}
	if toggled != "c1" {
		t.Fatalf("toggle callback got %q, want c1", toggled)
	}

	// 展开后回复内容必须出现。
	st.ExpandedReplies = map[string]bool{"c1": true}
	tt2 := render(t, st, Actions{})
	if !tt2.HasText("回复内容") {
		t.Fatalf("expanded replies missing: %v", tt2.Texts())
	}
	if !tt2.HasText("收起回复") {
		t.Fatalf("collapse label missing: %v", tt2.Texts())
	}
}

// TestDetailPlatformNotice checks that a platform with a known limitation
// says so, and that the notice can be dismissed.
func TestDetailPlatformNotice(t *testing.T) {
	st := baseState()
	st.PlatformNotice = "该平台的封面与播放可能不可用"
	var dismissed bool
	tt := render(t, st, Actions{OnDismissNotice: func() { dismissed = true }})
	if !tt.HasText("该平台的封面与播放可能不可用") {
		t.Fatalf("platform notice missing: %v", tt.Texts())
	}
	if err := tt.Click("知道了"); err != nil {
		t.Fatal(err)
	}
	if !dismissed {
		t.Fatal("the dismiss callback did not fire")
	}

	// 关闭后提示必须消失。
	st.PlatformNotice = ""
	tt2 := render(t, st, Actions{})
	if tt2.HasText("该平台的封面与播放可能不可用") {
		t.Fatalf("dismissed notice still rendered: %v", tt2.Texts())
	}
}

// TestApplyCommentsAlwaysClearsLoading pins the regression that made the
// page stuck on "正在加载评论…" forever.
//
// A comments request must always clear the loading flag: on success, on
// failure, and when appending another page.
func TestApplyCommentsAlwaysClearsLoading(t *testing.T) {
	page := core.ReviewPage{
		Items:      []core.Review{{ID: "c1", Author: "a", Content: "x"}},
		NextCursor: "cur",
		HasMore:    true,
		Total:      10,
		Source:     "app",
	}

	t.Run("success", func(t *testing.T) {
		st := baseState()
		st.CommentsLoading = true
		st.ApplyComments(page, nil, false)
		if st.CommentsLoading {
			t.Fatal("loading flag must be cleared after success")
		}
		if len(st.Comments.Items) != 1 || !st.CommentsMore {
			t.Fatalf("page not applied: %+v", st.Comments)
		}
	})

	t.Run("error", func(t *testing.T) {
		st := baseState()
		st.CommentsLoading = true
		st.ApplyComments(core.ReviewPage{}, errors.New("该平台暂不支持评论"), false)
		if st.CommentsLoading {
			t.Fatal("loading flag must be cleared after a failure")
		}
		if st.CommentsErr != "该平台暂不支持评论" {
			t.Fatalf("error not recorded: %q", st.CommentsErr)
		}
	})

	t.Run("more appends", func(t *testing.T) {
		st := baseState()
		st.Comments = core.ReviewPage{Items: []core.Review{{ID: "c1"}}, NextCursor: "a"}
		st.CommentsLoading = true
		st.ApplyComments(page, nil, true)
		if st.CommentsLoading {
			t.Fatal("loading flag must be cleared when appending")
		}
		if len(st.Comments.Items) != 2 {
			t.Fatalf("items = %d, want 2 (append)", len(st.Comments.Items))
		}
		if st.Comments.NextCursor != "cur" {
			t.Fatalf("next cursor = %q, want cur", st.Comments.NextCursor)
		}
	})
}

func TestDetailHomeButtonAndRightAnchors(t *testing.T) {
	st := baseState()
	st.Related = []core.Item{{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindSeries, ID: "s2"}, Title: "同系列第二季"}}
	homeClicked := false
	tt := render(t, st, Actions{
		OnGoHome: func() { homeClicked = true },
	})
	if !tt.HasText("主页") || !tt.HasText("简介") || !tt.HasText("选集") || !tt.HasText("推荐") || !tt.HasText("评论") {
		t.Fatalf("missing home button or anchor bar: %v", tt.Texts())
	}
	if err := tt.Click("主页"); err != nil {
		t.Fatal(err)
	}
	if !homeClicked {
		t.Fatal("OnGoHome was not triggered")
	}
	if err := tt.Click("选集"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if st.PendingAnchor != "" {
		t.Fatalf("PendingAnchor should be cleared after frame, got %q", st.PendingAnchor)
	}
}

func TestDetailSeasonsStrip(t *testing.T) {
	st := baseState()
	st.Detail.Seasons = []core.Item{
		{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindSeason, ID: "s1"}, Index: 1, Playable: true, Extra: map[string]string{"label": "第 1 季"}},
		{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindSeason, ID: "s2"}, Index: 2, Playable: true, Extra: map[string]string{"label": "第 2 季"}},
		{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindSeason, ID: "s3"}, Index: 3, Playable: false, Locked: true, Extra: map[string]string{"label": "第 3 季"}},
	}
	var picked string
	tt := render(t, st, Actions{
		OnSelectSeason: func(it core.Item) { picked = it.Ref.ID },
	})
	if !tt.HasText("分季（共 3 季）") || !tt.HasText("第 1 季") || !tt.HasText("第 2 季") || !tt.HasText("第 3 季") {
		t.Fatalf("missing seasons strip: %v", tt.Texts())
	}
	if err := tt.Click("第 2 季"); err != nil {
		t.Fatal(err)
	}
	if picked != "s2" {
		t.Fatalf("picked season = %q, want s2", picked)
	}
	// Clicking upcoming season must not trigger OnSelectSeason.
	picked = ""
	_ = tt.Click("第 3 季")
	if picked != "" {
		t.Fatalf("upcoming season must be disabled, got picked=%q", picked)
	}
}
