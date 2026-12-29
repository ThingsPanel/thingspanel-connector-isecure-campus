# 海康 iSecure Center 园区门禁目录

当前实现只读取 iSecure Center Artemis 门禁点目录。使用官方资源列表接口按页取得 `resourceType=door` 的资源，以 `indexCode` 作为上游唯一标识，以 `name` 作为 ThingsPanel 发现名称。门禁事件、停车场目录、车道、出入记录和余位尚未接入。此插件不订阅全局事件，不与相邻的 `hikvision-isecure` 视频插件共享或改写事件订阅。

## 现场条件

- 已部署 iSecure Center，并启用 Artemis API 网关。该门禁资源列表接口官方适配 V1.3 及以上，仍须按现场版本和补丁核实。
- 为本接入点分配单独 AppKey/AppSecret，并由海康管理员确认 API 及门禁资源查看权限。
- 使用 HTTPS 原站地址，不填写账号密码、路径或查询参数。内部 CA 可只读挂载并通过 `ISCE_CA_FILE` 指定。程序不跳过 TLS 证书检查。
- 本插件只查询门禁点目录。配置密钥保存在 ThingsPanel 服务接入点，不写入镜像或设备配置。

## 本地启动与检查

```sh
go test ./...
go test -race ./...
go vet ./...
CONNECTOR_SERVICE_IDENTIFIER=isecure-campus \
CONNECTOR_INSTANCE_ID=local-demo \
CONNECTOR_LISTEN_ADDR=:9001 go run .
```

启动前需 Go 1.22+ 且可下载 Go 模块。无 ThingsPanel 托管身份时，连接器仍可启动并提供健康检查与配置表单，平台绑定对账和 MQTT 遥测不会完成。测试使用 `httptest` 构造的确定性 Artemis JSON 响应，不连接海康或客户网络。


接入点表单字段是 `base_url`、`app_key`、`app_secret`。发现接口向 `/artemis/api/irds/v2/deviceResource/resources` 发送 `{ "pageNo": 1, "pageSize": 1000, "resourceType": "door" }`，逐页至官方 `total` 数量，并按 `indexCode` 去重。发现时返回门点编号和名称。绑定后每 30 秒按接入点读取一次门点目录，再检查对应门点是否仍存在；存在时通过绑定设备 MQTT 凭据上报 `door_catalog_present=1` 与 `observed_at`。这表示目录资源存在，不代表门当前开关状态、在线状态或通行结果。

安装清单为 `device-connector.yaml`，目前镜像地址是示例占位值，未生成签名目录，也未发布。插件只采用 ThingsPanel SDK 托管身份对账，厂商 AppKey 与平台运行身份分离。

## 已核实接口与边界

1. [海康官方 iSecure Center 资源列表 v2](https://open.hikvision.com/docs/3e8a7cf10f4d47c9b255b8a298bfd1d9) 定义 `POST /api/irds/v2/deviceResource/resources`、分页参数 `pageNo/pageSize`、资源类型 `door` 和响应 `data.total/data.list`。
2. [海康官方资源信息接口说明](https://open.hikvision.com/docs/docId?productId=5c67f1e2f05948198c909700&tagPath=API%E5%88%97%E8%A1%A8-%E8%B5%84%E6%BA%90%E7%9B%AE%E5%BD%95-%E8%B5%84%E6%BA%90%E4%BF%A1%E6%81%AF%E6%8E%A5%E5%8F%A3&version=%2F29c78ef52ca842c7933bd2b8e051e9d0) 将门禁点对象字段列为 `indexCode`、`name`、`resourceType`、`doorNo` 等。
3. [海康 Artemis 调用认证](https://open.hikvision.com/docs/c5ec27907da74982b9c2e3a4e8abee27) 定义 HMAC-SHA256、Base64 和签名头规则。实现只向固定门禁资源列表路径发送 JSON POST。
4. [iSecure Center 开放能力入口](https://open.hikvision.com/osp) 说明一卡通及车辆管控开放能力，但不能单独确认项目订阅权限、事件类型清单、停车场历史记录接口或余位 API 的具体路径和版本。

因此没有实现门禁事件订阅、事件补采、停车场余位或出入记录。虽然官方目录材料包含停车资源和车辆过车事件类型，但本轮未核实对应可调用的读接口、字段和现场权限。尤其不以事件回调代替历史补采，也不依据事件类型表猜 endpoint。另有停车终端 ISAPI 车位信息能力，属于终端协议，不作为 iSecure Center 平台接口证据。


## 许可与依赖

本目录新增代码采用 MIT，见 `LICENSE`。原有模板及上游 SDK 的版权和许可不因本插件而改变。运行依赖固定为 ThingsPanel Go SDK `v1.1.0`（Apache-2.0）与 Eclipse Paho MQTT Go `v1.5.0`（EPL-2.0 / EDL-1.0 双许可），其他传递依赖按其上游许可保留。未引入第三方海康代码或样例。

官方 API 文档是使用边界证据，不是客户现场授权凭据。真实联调前需核产品补丁、AppKey 权限、资源范围、目录样例和平台绑定/MQTT 读回。
