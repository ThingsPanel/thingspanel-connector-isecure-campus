# 海康 iSecure Center / HikCentral Professional 门禁连接器

本连接器通过海康 iSecure Center Artemis OpenAPI 读取门禁点目录，并将已绑定门点的目录存在情况上报到 ThingsPanel。默认isecure配置档用于门禁目录；显式选择HikCentral Professional配置档后，支持获授权门点的门控、状态及记录查询。两种产品接口不能混用。

## 支持范围

| 项目 | 当前能力 | 要求与限制 |
| --- | --- | --- |
| 门禁点发现 | 分页读取 `door` 资源，按 `indexCode` 去重 | 官方接口文档注明 iSecure Center V1.3 及以上，现场补丁和权限仍需核实 |
| 门点目录遥测 | `door_catalog_present=1`、`observed_at` | 只表示门点仍在平台目录中，不代表门状态、设备在线或通行结果 |
| 绑定管理 | 支持平台通知和周期对账，解绑后清理连接器缓存 | 需要 ThingsPanel 托管运行身份和设备 MQTT 凭据 |
| 门禁记录 | HCP配置档支持显式时间范围查询 | iSecure默认配置档仍不提供历史补采或事件订阅 |
| 停车场、余位、出入记录 | 未实现 | 终端 ISAPI 能力不作为 Artemis 平台能力依据 |
| HikCentral Professional 写操作 | 显式配置档可开门/关门 | 默认关闭，按绑定门点授权；不下发权限、不抬杆、不支付 |

连接器没有事件订阅或退订逻辑，因此不会更改同一环境中其他连接器的事件订阅。

## 安装配置

部署时由平台维护方配置连接器清单、镜像和托管身份。租户在接入点表单填写以下字段。

| 字段 | 用途 |
| --- | --- |
| `base_url` | iSecure Center HTTPS 原站地址，不含 `/artemis` 路径、凭据或查询参数 |
| `app_key` | 海康 Artemis AppKey |
| `app_secret` | 海康 Artemis AppSecret，表单密码字段 |

海康管理员需要为独立接入点分配 AppKey/AppSecret，并确认门禁资源目录的 API 权限和资源范围。使用受信任的 TLS 证书。内部 CA 可通过只读文件挂载，并以 `ISCE_CA_FILE` 指定。程序不提供跳过证书校验选项。

连接器托管身份和 MQTT broker 由 ThingsPanel 运行环境提供，不能放入租户的海康凭据表单。镜像环境的资源配置、签名目录和安装入口由平台维护方按目标环境另行确认。

## 使用方式

1. 新建服务接入点并填入海康 HTTPS 地址和专用 AppKey/AppSecret。
2. 在发现列表中选择门禁点并绑定到平台设备。
3. 连接器按目录刷新周期检查绑定的 `indexCode`。找到资源后，以绑定设备的 MQTT 凭据发布目录遥测。

示例遥测如下。

```json
{"door_catalog_present":1,"observed_at":"2026-12-29T10:00:00Z"}
```

`observed_at` 是连接器检查时间，不是门禁事件发生时间。目录查询失败时不会伪造“存在”遥测。

## 数据字段

| 字段 | 类型 | 含义 |
| --- | --- | --- |
| `door_catalog_present` | 整数 | 绑定的门点当前仍存在于门禁目录时为 `1` |
| `observed_at` | RFC3339 时间字符串 | 本地目录检查时间 |
| 上游标识 `indexCode` | 字符串 | 海康门点唯一标识，用于发现去重和绑定匹配 |
| 上游字段 `name` | 字符串 | 海康门禁点名称，用作发现显示名 |

## 安全和隐私

- 插件使用 HTTPS 和海康 Artemis HMAC-SHA256 请求签名。
- 海康密钥保存在租户接入配置中，不写入设备遥测、测试输出或文档样例。
- 不读取或保存人员、人脸、卡号、车牌、图片、视频或原始通行事件。
- 只有 HikCentral Professional 配置档显式启用写入后才调用固定门禁控制接口。

## 限制

当前没有真实 iSecure Center 现场授权、样本和平台读回记录。官方资源接口适配版本不等于现场通过。目录存在遥测不可用于门状态监控、出入审计或安防联动。

门禁历史事件和停车接口仍需获得对应版本官方 Artemis 文档、真实授权范围、字段语义、分页/时间范围和脱敏样本后再实现。开放平台产品介绍或设备 ISAPI 文档不足以证明平台接口兼容。

## 排障

| 现象 | 检查方向 |
| --- | --- |
| TLS 连接失败 | 检查 HTTPS 原站、DNS/网络和系统信任链。内部 CA 需只读挂载并正确设置 `ISCE_CA_FILE` |
| 认证或 API 错误 | 由海康管理员核对 AppKey/AppSecret、门禁资源查看权限、API 网关和现场版本 |
| 发现列表为空 | 确认当前接入点对门禁点有资源范围和查看权限，并检查官方返回总数 |
| 没有遥测 | 检查平台绑定是否对账成功、门点 `indexCode` 是否仍存在，以及设备 MQTT 凭据和 broker 状态 |
| 解绑后未清理 | 检查 ThingsPanel 托管身份是否能读取当前接入点及设备快照 |

连接器错误消息有意避免输出上游响应正文和敏感配置。排查时请勿开启会记录凭据或未脱敏载荷的代理日志。

## 开发检查

```sh
go test ./...
```

## 官方资料

- [iSecure Center 资源列表 v2](https://open.hikvision.com/docs/3e8a7cf10f4d47c9b255b8a298bfd1d9)
- [iSecure Center 资源信息接口与门禁点字段](https://open.hikvision.com/docs/docId?productId=5c67f1e2f05948198c909700&tagPath=API%E5%88%97%E8%A1%A8-%E8%B5%84%E6%BA%90%E7%9B%AE%E5%BD%95-%E8%B5%84%E6%BA%90%E4%BF%A1%E6%81%AF%E6%8E%A5%E5%8F%A3&version=%2F29c78ef52ca842c7933bd2b8e051e9d0)
- [海康 Artemis 调用认证](https://open.hikvision.com/docs/c5ec27907da74982b9c2e3a4e8abee27)

## 许可证

本目录自有代码采用 MIT，见随附 `LICENSE`。依赖许可证和版本记录见 `THIRD_PARTY_NOTICES.md`。SDK v1.1.0的官方Apache-2.0追溯授权原文见licenses/device-connector-sdk-go/。

## 目录管理命令

接入点显式设置 `enable_management=true` 后，可对已绑定设备发送 `refresh_catalog`。该命令通过已配置凭据重新读取完整官方门点目录，确认结果后发布遥测与 ACK。iSecure 默认配置档仍保持只读。

主题为 `plugin/isecure-campus/devices/command/<平台device_number>/<message_id>`，请求为 `{"method":"refresh_catalog","params":{}}`。回执主题为 `devices/command/response/<message_id>`，`result=0` 表示目录读取及遥测投递确认，失败为 `1`。参数不得指定地址、门点或其他目标。拒绝 retained 消息及进程生命周期内重复 ID，最多记录 10000 个 ID，容量满后拒绝新命令。重启后需由调用方使用新 ID。

刷新遥测增加 `catalog_query_ok`、`catalog_count`、`catalog_baseline_known`、`catalog_added`、`catalog_removed`。首次刷新建立基线，增减数为 0；后续刷新与同绑定上次手动刷新比较。完整目录中门点消失时 `door_catalog_present=0`，查询失败仅上报 `catalog_query_ok=0` 并返回失败 ACK。差异基线仅保存在进程内。

## HikCentral Professional 独立配置档

设置 `api_profile=hikcentral-professional-v1` 并填写 `user_id`。默认 `isecure` 配置档不会调用这些 HCP API。HCP 发现改用 `/api/resource/v1/acsDoor/acsDoorList`，ID 采用 `doorIndexCode`。现场产品、版本与用户权限必须与资料逐项核验，须按现场HCP产品、版本和API权限核对兼容性。

显式设置 `enable_control=true` 后，MQTT 方法 `open`、`close` 使用空 `params`，固定向已绑定的门点调用 `/api/acs/v1/door/doControl`，分别传 `controlType=2/1`、`controlDirection=0`。只有返回该门点的 `controlResultCode=0` 才继续通过 `/api/resource/v1/acsDoor/indexCode/acsDoorInfo` 独立读取状态。遥测 `door_state_raw` 保留平台原值，`control_request_accepted=1` 表示厂商请求成功，`physical_action_confirmed=0` 表示未宣称物理动作完成。失败或回读缺失返回失败 ACK，动作可能已经执行，请先检查状态再决定是否发新请求。

`enable_management=true` 开启 `read_door` 与 `query_events`。记录查询只接受 `start_time`、`end_time`（含时区的 RFC3339）和整数 `event_type`，时间窗最长 31 天，自动分页最多 100 页，每页 100。查询固定限制为绑定门点，校验返回门点范围，按 `eventId` 去重，只上报 `access_record_count`、`event_query_ok`，不返回人员、卡号、图片。该能力是明确时间范围内的按需查询，没有持久历史补采游标。

### HCP命令例子

先设置 `api_profile=hikcentral-professional-v1` 并填写获授权的 `user_id`；需要门控时显式开启 `enable_control=true`，需要读取/查询时开启 `enable_management=true`。默认isecure配置档不调用HCP门控。发送到 `plugin/isecure-campus/devices/command/<平台device_number>/<message_id>`：

```json
{"method":"open","params":{}}
{"method":"close","params":{}}
{"method":"read_door","params":{}}
```

`query_events`按上文要求填写start_time、end_time和经现场核对的整数event_type；不能用命令覆盖目标门点。open/close先确认该门点controlResultCode=0，再独立读取原始状态。control_request_accepted=1只表示厂商受理，physical_action_confirmed=0明确不声称门扇物理动作已完成。
