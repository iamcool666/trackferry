# 赞赏进度

关于页和 README 上的「下一程」进度都从这里来。每天更新时，在 GitHub 网页上改两个文件：

1. **`progress.json`**：改 `raised`（已攒多少元）、`backers`（几位朋友）、`updated`（日期）。关于页读的是这个文件。
2. **`progress.svg`**：开头两行注释之间那一小块，改成同样的数字：

   ```
   <style>svg{--raised:25}</style>            ← 已攒的金额，只写数字
   <text id="raised">¥25</text>               ← 卡片上显示的金额
   <text id="backers">已经攒下，来自 2 位朋友</text>
   <text id="updated">作者每天更新 · 最近 2026-12-04</text>
   ```

   README 引用的就是这张图。鱼游到哪、哪座码头点亮、下一档是哪个，都按 `--raised` 自己算，别处不用动。

两边没改齐时，`go test ./funding/...` 会报错。

改档位（金额或标题）时，先改 `progress.json` 的 `goals`，再在本地运行 `go run ./funding/card` 重画卡片。

`progress.json` 写错了（不是合法 JSON、金额是负数、档位没有从小到大排）时，服务器不会采用，会接着用上一次读到的数字。
