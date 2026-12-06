# internal/acrylic —— 与上游 skill 资产的偏离

这个包是 `mygo-acrylic` skill 资产（`assets/acrylic/`）的一份拷贝，抄来给
Velan 用的。**它不是上游的一部分**：升级 skill 时不要静默覆盖，要照下面这张
表逐条合并。

上游资产：`mygo-acrylic` skill 的 `assets/acrylic/`（`acrylic.go`、`tokens.go`、
`controls.go`、`gallery.go`、`icons.go`）。

## 偏离清单

| # | 偏离 | 为什么 | 上游怎么改回来 |
|---|---|---|---|
| 1 | **每个控件都收一个 `key string` 参数**，并用 `c.Key(key)` 建控件 | MyGo 的 `c.Key` 是「下一个控件的身份」。没有 key，控件的状态（焦点、悬停、按下、输入中的文字）只能靠位置认：列表重排、前面多出一个控件，状态就跟错人。BLUEPRINT §1.2 第 3 条要求跨帧的元素身份。 | 删掉参数，把 `c.Key(key)` 换回 `c`。**只在 Velan 不再需要跨帧身份时才这么做。** |
| 2 | **`Button` 与 `PrimaryButton` 多收一个 `icon *ui.SVG`** | Velan 的按钮普遍带图标（`theme.PrimaryButton(c, key, pal, icon, label)`）。上游那两颗按钮只有文字，直接搬过来会把几十个调用点的图标丢掉。 | 删掉参数与 `Icon(...)` 那一行。 |

其余部分（`acrylic.go` 的三层模型、`tokens.go` 的调色板与阶梯、
`gallery.go` 的样板间、`icons.go` 的图标包装）与上游逐字一致。

## 合并上游更新的做法

1. 把上游 `assets/acrylic/` 的新版本拷进一个临时目录；
2. 逐文件对比，只把**偏离清单之外**的改动搬进来；
3. 偏离清单里的两条如果上游改了语义，重新判断这一轮要不要跟上；
4. 跑 `go test ./internal/acrylic/...`：
   `TestAcrylicLayersUseWashes` 守层色、`TestComponentsLetTheMaterialThrough`
   用品红窗口底反查每个控件有没有铺实色、`TestGalleryShots` 把样板间画一遍
   （`ACRYLIC_SHOT=目录` 时把截图写出去）。

## Velan 自己的约定

- 调色板不从上游取：`theme.AcrylicPalette` 覆写了 `Ground`（#0B0E14）、
  `Card`（#10151F）、`Accent`（#2DD4BF）等品牌令牌。亚克力是**材质系统**，
  不是调色板 —— 深蓝微澜的品牌色不能被上游的中性灰替掉。
- `theme/kit.go` 是页面与这套材质之间唯一的适配层。页面不直接 import
  `internal/acrylic`，也不直接用不透明的层色（守则测试 `internal/app/guard`
  盯着这件事）。
