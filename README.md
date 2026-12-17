# 音乐格式转换

在 Windows 上，把 NCM、MFLAC 和 MGG 文件一起拖进窗口，选好保存位置，就能按队列批量处理。程序会保留原文件，遇到同名文件也不会覆盖。

**[下载 Windows 64 位便携版（ZIP）](https://github.com/jimmyLiu-ai/music-format-converter/releases/latest/download/MusicFormatConverter-Windows-x64.zip)**　·　[版本说明与校验值](https://github.com/jimmyLiu-ai/music-format-converter/releases/latest)

解压后双击 `音乐格式转换.exe`，无需安装开发工具。请保留随包提供的 `THIRD-PARTY-NOTICES.txt`。便携版不含第三方 QQ 转换工具，使用条件见下表。

| 深色唱片 · 转换队列 | 复古磁带 · 拖入文件 |
| :---: | :---: |
| [![深色唱片主题下的混合文件队列](docs/screenshots/vinyl.png)](docs/screenshots/vinyl.png) | [![复古磁带主题下的文件导入界面](docs/screenshots/tape.png)](docs/screenshots/tape.png) |

点击图片可放大。截图中的文件名和进度仅作界面演示。

## 支持的格式

| 输入 | 输出 | 运行条件 |
| --- | --- | --- |
| 网易云音乐 `.ncm` | MP3 或 FLAC | 根据文件中的音频格式自动确定 |
| QQ 音乐 `.mflac` | FLAC | 需要额外的 QQ 转换工具和运行中的 QQ 音乐客户端 |
| QQ 音乐 `.mgg` | OGG | 同上 |

输出格式取决于源文件。程序不会把 MP3 转成无损音频。请仅处理你拥有或已获准转换的音频。

## 使用方法

1. 打开程序，将文件或文件夹拖入窗口。程序会扫描子文件夹并跳过重复路径。
2. 在底部选择保存位置。默认保存在各自的源文件夹，也可统一保存到其他目录。
3. 点击 **开始转换**。一项失败后，队列会继续处理其他文件。点击失败项右侧的重试按钮可单独重试。
4. 点击已完成项旁的文件夹图标查看结果。**清空列表** 只移除任务。

点击 **停止转换** 后，程序会先完成当前文件。切换 **唱片** 和 **磁带** 不会打断队列，程序会记住主题和保存位置。

## 在 Windows 上构建

如果要修改功能或自行编译，构建需要 Windows x64、[PowerShell 7](https://github.com/PowerShell/PowerShell)、[Go 1.24 或更高版本](https://go.dev/dl/) 和 [Node.js 22 或 24](https://nodejs.org/)。运行时需要 [Microsoft Edge WebView2](https://developer.microsoft.com/microsoft-edge/webview2/)。

在 PowerShell 7 中运行以下命令。首次构建需要联网获取依赖。

```powershell
git clone https://github.com/jimmyLiu-ai/music-format-converter.git
Set-Location music-format-converter
./build.ps1
& './build/音乐格式转换/音乐格式转换.exe'
```

构建脚本根据锁文件安装前端依赖、编译 TypeScript、生成 Windows 图标和版本信息，再将界面嵌入桌面程序。修改代码后，先关闭正在运行的目标程序，再运行 `./build.ps1`。

### 可选的 QQ 音乐支持

QQ 音乐任务依赖单独的 [qqmusic_decrypt](https://github.com/luyikk/qqmusic_decrypt)。如有权使用该工具，请将兼容的 `qqmusic_des.exe` 放在主程序旁的 `tools` 子目录中。构建脚本不会下载或打包这个工具。实际兼容性取决于外部工具、客户端和文件版本。

```text
音乐格式转换/
├── 音乐格式转换.exe
└── tools/
    └── qqmusic_des.exe
```

## 项目结构

| 路径 | 职责 |
| --- | --- |
| `frontend/` | TypeScript 界面、主题和任务队列 |
| `main.go`、`app.go` | 桌面窗口、拖放、文件选择与扫描 |
| `convert.go`、`audio.go` | 逐项调用转换程序，在独立目录中处理文件 |
| `validate.go` | 保存前检查 MP3、FLAC 和 OGG 文件结构 |
| `winres/`、`build.ps1` | Windows 资源和构建脚本 |

构建后可在项目根目录执行 `go vet -tags 'desktop,production' ./...` 和 `go mod verify`，分别检查 Go 代码和依赖完整性。

## 相关项目

桌面窗口使用 [Wails](https://github.com/wailsapp/wails)，NCM 处理使用 [ncmdump-go](https://git.taurusxin.com/taurusxin/ncmdump-go)，界面交互参考了 [ncmdump-gui](https://git.taurusxin.com/taurusxin/ncmdump-gui)。FLAC 检查使用 [mewkiz/flac](https://github.com/mewkiz/flac)。各依赖的许可说明见对应项目。
