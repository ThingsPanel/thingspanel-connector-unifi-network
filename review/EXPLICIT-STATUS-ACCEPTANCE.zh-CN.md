# UniFi Network 状态修复候选：配置与验收（评审用，尚未正式发行）

## 最短配置路径
1. 使用支持本地 Network Integration API 的 UniFi Console，建立仅需要查看已纳管设备的授权 API Key。不要使用管理员的通用凭据。确认实际机型/Network 版本支持 /proxy/network/integration/v1/sites 及对应 sites/{id}/devices。
2. ThingsPanel 的 UniFi Network 服务接入填写 HTTPS origin（如 `https://console.example.internal`）和 API Key。证书域名须匹配，颁发者须被连接器容器信任。运营者仅允许本租户授权的目标地址 /32 或 /128；不要关闭证书校验或放宽全网网络权限。使用独立租户实例和隔离网络；正式平台共享服务身份不能替代隔离。
3. 从服务发现的设备列表选择所需 AP/交换机等已纳管设备并绑定；保留自动生成的 remote_id，不手填上游标识。配置独立的 UniFi 设备配置（不要覆盖已有共享方案）。正式后端 v1.4.9 的状态投影需同时设置 heartbeat=0、online_timeout=0，才按设备显式状态而非遥测活动判定在线。在设备配置的其他配置 JSON 中对应 `{"heartbeat":0,"online_timeout":0}`；通过平台正常编辑该专用配置，保留其它字段，不直接改数据库。具体 UI 字段名称以当前客户端实际版本为准。
4. 物模型可呈现字符串 state、model、firmware_version、observed_at，以及可选布尔 firmware_updatable。仅精确 ONLINE 报在线；OFFLINE、过渡、错误及未知状态均报“未确认在线”，不意味着已证实断电。observed_at 是连接器采集时间，不是厂商设备心跳时间。请求失败时不要将历史 state 读作最新状态。
5. 只读：没有重启、升级、端口控制或客户端身份采集功能。功能验证完成前不要对生产设备启用自动化或将此状态作为安全告警唯一来源。

## 独立验收
- 两台设备分别 ONLINE/OFFLINE，再交换。核对两台的 state 和平台在线标识均独立变化，而不是只检查 API HTTP 200。
- 对于 UPDATING/未知状态，不得显示已确认在线。
- 即使旧模式有新的遥测，离线也不得误报在线。已实测 v1.4.9 的非零 heartbeat/online_timeout 会把此类新遥测视为活动在线，因此该模式不适用。
- 真实厂商设备、正式安全安装及撤销后不能访问其它租户仍须独立确认；TLS 合成控制台测试不等于真机验收。
- 本文仅适用于评审候选，现有市场 1.0.0 未更新。正式签名、发行及配置导入验收之前不能声称用户已可通过正式安装器装入新版本。

## 已完成的真实隔离验收
[CI52686020330](https://github.com/ThingsPanel/thingspanel-connector-unifi-network/actions/runs/52686020330) 在精确后端 333504939eac3723af937ed5e5171f3ecc3a0dc1、正式 Mosquitto 源码 pin、真实 PostgreSQL/Redis 和独立连接器 Paho 上验证以下三阶段，双零配置的 is_online 与 state 字段均从实际数据库读回：
| 阶段 | 设备A | 设备B |
|---|---|---|
|1| ONLINE → 1 | OFFLINE → 0 |
|2| OFFLINE → 0 | ONLINE → 1 |
|3| UPDATING → 0 | FUTURE_STATE → 0 |

原正式数据库投影实验 CI52667472206 同时确认非零 heartbeat 或 online_timeout 会把新遥测当在线；不要覆盖既有共享配置。两次原生实验初始失败均为试验架构修复：正式测试 fixture 缺迁移、后台无关下行权限要求提前存在设备绑定；最终仅将原正式迁移补到隔离测试并缩小后台权限至所需订阅，未改正式运行时授权。真实TLS控制台响应模拟，非物理设备；尚未证明实际控制台可信证书和单租户隔离/正式签名部署。不同租户共享的设备服务凭据、全局允许地址不是租户隔离，不能作为正式安全安装依据。
