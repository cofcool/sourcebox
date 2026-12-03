# 桌面版

使用 MyGo 原生组件实现。番茄钟支持 Android `work:N;break:N` 计时规则、MyGo 桌面通知和休息期间的全屏遮罩。数据同步入口集中在设置界面。

## 构建版本信息

设置页“关于”信息中的 `BuildDate` 和 `CommitID` 可通过 Go linker flags 注入。`BuildDate` 使用 `yyyyMMddHH` 格式，`CommitID` 使用 Git 短提交 ID：

```sh
BUILD_DATE=$(date +%Y%m%d%H)
COMMIT_ID=$(git rev-parse --short HEAD)
go build -ldflags "-X github.com/example/thesourcebox-desktop/internal/app.BuildDate=$BUILD_DATE -X github.com/example/thesourcebox-desktop/internal/app.CommitID=$COMMIT_ID" -o thesourcebox .
```

未注入时，应用尝试从 Go 构建信息读取 Git 提交时间和版本；不可用时显示 `unknown`。