# Spanflow

[下载 Windows x64 便携版 v0.1.0](https://github.com/brandoncummingssq521-spec/Spanflow/releases/download/v0.1.0/spanflow-0.1.0-windows-amd64.zip) · [English](README.md) · [完整命令说明](docs/commands.md) · [复测方法](docs/benchmarks.md)

一个给终端和编程助手使用的本地命令行工具。一次读取多个源码区间、定位命中行、提取 Python 定义，或者只返回需要的 JSON 字段。无需账号、常驻服务或模型接口。

## 在 Windows 上试用

解压 Windows x64 便携包，在含有 bin 文件夹的目录打开 PowerShell。以下四条命令不依赖 Python。

~~~powershell
.\bin\spanflow.exe doctor
.\bin\spanflow.exe find normalize examples/app.py
.\bin\spanflow.exe lines examples/app.py:4-5 examples/app.py:9-11
.\bin\spanflow.exe json examples/data.json /build/name /build/parts/1/size
~~~

最后一条返回 `["demo",128]`。跨目录使用时调用程序绝对路径。工具不修改系统 PATH 或任何 Codex 配置。

## 从源码构建

需要 Go 1.22 或更新版本，在 go.mod 所在目录执行。Go 部分只使用标准库。

~~~powershell
go test ./...
go build -trimpath -o bin/spanflow.exe .
python tests/smoke.py bin/spanflow.exe
~~~

本次仅发布 Windows x64 版。测试脚本需要 Python 3.11+。指定已有解释器时将环境变量 `SPANFLOW_PYTHON` 设为可执行文件的绝对路径。

## 九个子命令

| 子命令 | 用法与边界 |
| --- | --- |
| `start examples --brief` | 项目入口、STATUS.md 和 BRIEF.md 各前 30 行。Git 仓库最多显示 12 个变化，支持 --no-git。 |
| `code examples/app.py Reader.fetch normalize` | 通过 AST 提取定义和装饰器，不导入目标代码。--lines 0 返回完整定义。 |
| `find normalize examples/app.py` | 区分大小写的原文检索，返回命中行号和前后各两行。 |
| `lines examples/app.py:4-5 examples/app.py:9-11` | 行号从 1 开始，包含两端。同文件多段相邻排列时只读取一次。 |
| `json examples/data.json /build/parts/1/size` | 数组下标从 0 开始。按请求顺序返回数组，支持转义键。 |
| `hash examples/app.py examples/data.json` | 按顺序输出字节数、完整 SHA256 和文件路径。 |
| `check --isolated examples/app.py` | 调用 Ruff，按规则汇总并分别统计修复类别。默认沿用项目规则，仅明确需要时使用 --isolated。 |
| `media clip.mp4 voice.wav` | 换成自己的文件。调用支持 fd 协议的 ffprobe，最多四路并行。 |
| `vault-check examples/notes` | 只读检查指定目录内 Markdown 双链。显式加 --write-index 才生成 SPANFLOW_INDEX.md。 |

start、code 和 vault-check 使用内嵌的 Python 源码，需要本机 Python 3.11+。check、media 分别需要 Ruff、ffprobe。其他四项只需可执行文件。doctor 列出发现的程序路径，全量检查用 `python tests/smoke.py bin/spanflow.exe --full`。

## 接入与安全

只在确认授权、无敏感内容的文件上使用。文件名检查无法识别所有凭证。输出、临时诊断可能包含本机路径和源码，不要直接公开。不要让助手自动运行仓库中的外部脚本。

若要接入 Codex，可把 [示例指令](examples/AGENTS.example.md) 按需合并进自己的项目约定。无需替换现有规则。保留原有权限与项目验收。项目使用 [MIT 许可证](LICENSE)。
