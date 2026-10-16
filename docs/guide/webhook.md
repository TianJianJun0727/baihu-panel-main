# 原生 Webhook 触发（实现候选）

此功能默认关闭，当前为待集成验证的开发候选。部署前必须完成仓库根目录 `IMPLEMENTATION_STATUS.md` 中的阻断项。

## 配置任务

测试环境开启 `BH_WEBHOOK_ENABLED=true`，配置只包含源地址的 `BH_WEBHOOK_BASE_URL`，使用 SQLite/WAL/FULL。任务管理中创建本地普通任务，选择“Webhook 请求”，填写命令并保存。Webhook-only 任务不填写 Cron，也不会注册 Cron。

完整触发 URL 仅创建或轮换时展示一次，关闭窗口后只能重新生成。URL 相当于密钥，不要写入通知、访问日志或公开页面。可在编辑任务中配置接收开关、Body 上限、幂等键模式和 Header/Query 白名单。

## 调用协议

```http
POST /<URLPrefix>/hooks/<endpoint_id>/<random_token>
Content-Type: application/json
Idempotency-Key: stable-event-id

{"orderId":"123456"}
```

首次成功提交接收记录返回 202；同一个幂等键与相同请求返回 200 和原 delivery_id；相同键不同请求返回 409。接收/执行容量不足返回 429，存储或服务不可用返回 503。不要通过 GET 触发任务。JSON 业务标识建议使用字符串。

202 不表示脚本运行成功，不保证外部业务恰好执行一次。调用方应按业务事件保留同一个幂等键，在超时/丢响应后以相同数据重发。已终止执行是否重放，需要人工核实副作用。

## 脚本读取

运行时提供固定变量：

| 环境变量 | 内容 |
| --- | --- |
| BAIHU_TRIGGER_TYPE | webhook |
| BAIHU_WEBHOOK_DELIVERY_ID | 本次接收记录 ID |
| BAIHU_WEBHOOK_BODY_FILE | 原始请求体文件的绝对路径 |
| BAIHU_WEBHOOK_CONTEXT_FILE | JSON 上下文文件的绝对路径 |

Python 和 Node.js 示例在 `examples/webhook/`。把需要的示例放到自己的脚本目录，任务命令执行该文件。不要从请求内容拼接命令，不要将凭证或整份业务 Body 打印进日志。普通“手动运行”入口对 Webhook 任务拒绝执行，测试应调用 URL，或在请求历史中重放。

## 日志与生命周期

请求先持久化为 pending，派发后 queued，执行器准备阶段关联白虎 log_id 并转为 running。结果为 succeeded / failed / timed_out / cancelled / interrupted。请求历史可查看原始 Body、日志 ID并发起确认后的重放。重放是新请求，使用当前脚本，不复用原来的运行副作用。

上下文文件每次执行独立创建，结束后清理。重启只恢复尚未开始执行的请求；已有运行标记转为 interrupted，不自动重复执行。

## 单机与安全边界

仅支持单实例文件 SQLite，不支持多个面板进程共享接收库，不支持远程 Agent。原子接收要求 synchronous=FULL；同一 SQLite 文件使用排他租约。既有任务执行器不是不可信代码沙箱。

当前未实现第三方 HMAC 验证。只在受控内网测试。即使使用随机 URL，生产部署也应使用 TLS，并只按需暴露 Hook 路由。

反向代理必须屏蔽 `/hooks/` 路径和 Query 的凭证。例如 Nginx 可以对该 location 关闭访问日志，或使用不包含 URI/Query 的专用格式；不能只依赖面板应用日志脱敏。不要把 URL 的 Token 与面板管理员登录凭证混用。

不得在接收服务运行期间恢复数据库；恢复前维护屏障尚未完整实现。保留任务与 SQLite 文件备份，但备份中可能包含原始业务请求，需按敏感数据管理。
