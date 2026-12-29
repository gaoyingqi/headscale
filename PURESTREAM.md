# PureStream fork 说明

本仓库是 [juanfont/headscale](https://github.com/juanfont/headscale) 的 PureStream 维护 fork。

## 分支模型

| 分支 | 用途 |
|---|---|
| `main` | 只跟随官方 `upstream/main`，不提交本地改动 |
| `purestream` | 官方 release tag + PureStream 补丁；升级时先 rebase 到新 tag |

发布 tag 命名：`v0.29.x-purestream.N`。

## 当前补丁

### 1. DERP relay 准入（默认完全关闭）

配置：

```yaml
purestream:
  relay:
    mode: off   # off | open
```

- `off`（默认）：内嵌 DERP 的 relay admission 只放行带 `tag:pure-relay-*` 的节点；其余节点一律拒绝。
- `open`：恢复上游行为，所有已注册节点可中继（排障/回退用）。
- `off` 要求 `derp.server.verify_clients: true`，否则启动时配置校验失败——admission 是强制点，关闭它等于没有控制。

实现位置：

| 文件 | 作用 |
|---|---|
| `hscontrol/types/purestream.go` | `PureStreamConfig` / `TagsMayUseRelay` 判定 |
| `hscontrol/types/config.go` | 配置字段、默认值 `off`、合法性校验 |
| `hscontrol/handlers.go` | DERP `/verify` admission：只放行中继权益 tag |
| `hscontrol/mapper/builder.go` | 未授权节点下发 `STUNOnly` DERP map |
| `hscontrol/metrics.go` | `headscale_derp_relay_admission_total{result}` |

行为：

- 授权判定在服务端完成，修改客户端无法绕过。
- STUN（UDP 3478）与直连打洞保留；relay 流量被拒绝。
- 当前不售卖中转，没有节点会带 `tag:pure-relay-*`，等价于全部节点禁用 relay。
- 后续接订阅权益时，由 Central 通过 `SetTags` 维护 `tag:pure-relay-*`，撤销即移除 tag，无需再改客户端。

### 2. 节点 expire 缺失节点返回 NotFound + 访问日志 X-Request-ID

- `ExpireNode` 的 `disable_expiry` 分支与正常过期分支，对已不在 NodeStore 的节点
  统一返回 gRPC `NotFound`（`node not found: <id>`，grpc-gateway 映射为 HTTP 404），
  避免并发撤销/替换时暴露为 500，供 Central 幂等处理。
- HTTP 访问日志记录入站 `X-Request-ID` 到 `request_id` 字段：只取请求头原值（不取
  chi 自动生成的 request ID），移除控制字符并截断到 128 字符，空值省略该字段，
  便于按 Central 透传的关联 ID 排障。

实现位置：

| 文件 | 作用 |
|---|---|
| `hscontrol/grpcv1.go` | `ExpireNode` 将 `state.ErrNodeNotInNodeStore` / `state.ErrNodeNotFound` 映射为 gRPC `NotFound` |
| `hscontrol/app.go` | `zerologLogEntry` 记录并输出清洗、截断后的入站 `X-Request-ID` |
| `hscontrol/grpcv1_test.go` | 缺失节点在两种 expiry 分支均返回 `NotFound` 的回归测试 |
| `hscontrol/app_test.go` | `X-Request-ID` 清洗/截断与访问日志字段单测 |

## 验证

```sh
go build ./...
go test ./hscontrol/types ./hscontrol -run 'ExpireNode|PureStream|DERPAdmission'
go test ./hscontrol/mapper ./hscontrol/state
```

真实服务验证可用 purestream 仓库的 `scripts/test_tunnel_e2e.sh`，设置 `HEADSCALE_BIN` 指向本 fork 构建的二进制。`mode=off` 时该 E2E 仍应通过（loopback 直连）；客户端日志应出现 `no non-STUNOnly nodes for region 999`。

## 升级上游

```sh
git fetch upstream --tags
git switch purestream
git rebase v0.30.x
# 解决冲突后重新跑上面的验证
git tag v0.30.x-purestream.1
```
