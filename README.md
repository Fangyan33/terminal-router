# terminal-router

`terminal-router` 是一个用于 ttyd 类 Web 终端的 Go 反向代理。

请求链路：

```text
client -> terminal-router -> pod(ttyd:7681)
```

路由器会从 `Host` 中提取 pod 名称，从 Cookie 中读取并校验 JWT，检查 JWT 中 `pod` claim 携带的 Pod IP 是否与 Kubernetes 当前查询到的 Pod IP 一致。只有校验通过后，才会把 HTTP/WebSocket 流量代理到 `podIP:7681`。

## 配置

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `LISTEN_ADDR` | `:8080` | HTTP 监听地址。 |
| `JWT_COOKIE_NAME` | `terminal_token` | 保存 JWT 的 Cookie 名称。 |
| `JWT_HS256_SECRET` | 必填 | HS256 签名密钥。 |
| `JWT_POD_IP_CLAIM` | `pod` | JWT 中保存 Pod IP 的 claim 名称。 |
| `HOST_DOMAIN_SUFFIX` | 空 | 从 Host 中移除的域名后缀，例如 `.domain.com`。 |
| `K8S_NAMESPACE` | `default` | 查询 Pod 时使用的 namespace。 |
| `K8S_API_SERVER` | 集群内环境变量推导 | Kubernetes API 地址。 |
| `K8S_BEARER_TOKEN` | 空 | Kubernetes API bearer token。 |
| `K8S_BEARER_TOKEN_FILE` | ServiceAccount token 路径 | 当 `K8S_BEARER_TOKEN` 为空时读取的 token 文件。 |
| `K8S_CA_FILE` | ServiceAccount CA 路径 | Kubernetes API CA 文件。 |
| `K8S_INSECURE_SKIP_TLS_VERIFY` | `false` | 是否跳过 Kubernetes API TLS 校验。 |
| `UPSTREAM_PORT` | `7681` | ttyd 上游端口。 |
| `POD_CACHE_TTL` | `5s` | 成功查询 Pod IP 后的缓存时间。 |

## 示例

如果请求 Host 为 `pod-a.domain.com`，可以配置：

```sh
HOST_DOMAIN_SUFFIX=.domain.com
JWT_COOKIE_NAME=terminal_token
JWT_HS256_SECRET=change-me
K8S_NAMESPACE=terminals
```

JWT payload 必须包含 Pod IP：

```json
{
  "pod": "10.244.1.23",
  "exp": 1790000000
}
```

路由器会查询：

```text
GET /api/v1/namespaces/terminals/pods/pod-a
```

如果返回的 `status.podIP` 等于 `10.244.1.23`，请求会被代理到 `http://10.244.1.23:7681`。

## 健康检查和指标

- `GET /healthz`
- `GET /metrics`

`/metrics` 使用 Prometheus 文本格式输出指标。

## 开发

源代码位于 `src/` 目录。

当默认 Go cache 不可写时，可以显式指定 cache 路径运行测试：

```sh
GOCACHE=/tmp/go-build GOMODCACHE=/tmp/go-mod go test ./...
```

构建二进制：

```sh
go build -buildvcs=false -o terminal-router ./src
```

## 容器镜像

构建镜像：

```sh
docker build -t terminal-router:latest .
```

Dockerfile 使用 Go builder 阶段编译二进制，运行阶段使用 Alpine 镜像，并以非 root 用户运行程序。

## Kubernetes

示例清单位于 `deploy/kubernetes/terminal-router.yaml`。

应用前需要按实际环境调整：

- 如果不部署到 `default` namespace，更新所有 `metadata.namespace`。
- 更新 ConfigMap 中的 `HOST_DOMAIN_SUFFIX`。
- 更新 ConfigMap 中的 `K8S_NAMESPACE`。
- 更新 Secret 中的 `JWT_HS256_SECRET`。
- 更新 Deployment 中的 `image`。

验证清单：

```sh
kubectl apply --dry-run=client -f deploy/kubernetes/terminal-router.yaml
```
