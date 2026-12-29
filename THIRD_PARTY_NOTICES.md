# 第三方来源与许可记录

核验日期为 2026-12-29。没有复制相邻海康插件源码、厂商代码或样例。

| 项目 | 锁定版本 | 用途 | 许可核验 |
| --- | --- | --- | --- |
| ThingsPanel Device Connector SDK for Go | v1.1.0 | 平台服务、表单、托管身份、设备绑定 | Apache-2.0；官方追溯授权覆盖v1.1.0，原文见licenses/device-connector-sdk-go/。 |
| Eclipse Paho MQTT Go | v1.5.0 | 设备 MQTT 遥测 | 上游模块 LICENSE 明示 EPL-2.0 与 EDL-1.0 双许可。 |
| Gorilla WebSocket | v1.5.3 | Paho 间接依赖 | 上游 LICENSE，BSD 风格许可。 |
| golang.org/x/net | v0.27.0 | Paho 间接依赖 | 上游 LICENSE，BSD 风格许可。 |
| golang.org/x/sync | v0.7.0 | Paho 间接依赖 | 上游 LICENSE，BSD 风格许可。 |

模块版本与校验值见 `go.mod`、`go.sum`。Go 编译工具链自带依赖项按其上游声明执行。此清单记录本机模块缓存中的许可文件状态，不替代正式法律审阅。自有新增代码按本目录 `LICENSE` 使用 MIT。分发时保留SDK及第三方原始声明。
