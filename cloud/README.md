# 星环疾航 1.2.2 联机服务

此目录只用于运营方部署。玩家启动 Windows 游戏无需安装 Node。正式客户端的默认服务地址为 `https://play.mc1271.dpdns.org`。源码和测试包不会自动创建任何线上资源。部署前确认目标区域、账号、用量限制和预算。

## 在本地验证

在此目录使用 Node.js 24 及 npm。

```sh
npm ci
npm test
npm run deploy -- --custom --dry-run
```

测试使用 Miniflare 运行 workerd、D1 与 Durable Objects。测试客户端通过环回网络建立 WebSocket。Google、Microsoft 和 Resend 的上游响应由测试隔离层模拟，测试不会向真实邮箱发信。正式入口不包含固定验证码或测试登录。执行 `npm run dev:fixture` 可启动仅绑定 127.0.0.1:18771 的独立测试实例，模拟验证码只显示于该测试终端。禁止将该实例暴露到互联网。

邮件配置与限制见 [MAIL-PROVIDERS.md](MAIL-PROVIDERS.md)，验证记录见 [MAIL-TESTS.txt](MAIL-TESTS.txt)。

## 首次部署

1. 在 Cloudflare 中选择拥有 mc1271.dpdns.org 的账号。确认 `orbitrush-api` 这个 Worker 名称和 `orbitrush` 这个 D1 名称未被其他业务占用。为专用的 API token 仅分配该账号和该区域所需的 Workers、D1、定时任务、域名绑定和 DNS 读取权限。保持已存在站点、路由、DNS、证书不变。
2. 在当前终端的安全环境中设置 `CLOUDFLARE_API_TOKEN`、`CLOUDFLARE_ACCOUNT_ID`、`ORBIT_ZONE_ID`。不要将值写入提交、公开构建日志或客户端。如已部署本游戏，沿用这个项目已有的 D1 数据库。首次创建时运行 `npx wrangler d1 create orbitrush`，将返回的数据库 UUID 设置为 `ORBIT_D1_ID`。仓库中的全零 UUID 仅供本地检查，部署脚本会在临时配置中替换它。
3. 执行 `npm run deploy -- --custom`。脚本先检查同名自定义域和 DNS，遇到其他服务或已有独立记录时中止。之后它应用尚未执行的数据库迁移并部署独立 Worker，自定义域模式下关闭 workers.dev。若 API 控制台提示替换其他域名或记录，请停止，核实所有权。后续更新使用相同的命令。若仅为新建的隔离测试环境部署到 workers.dev，可省略 `--custom`，并在测试构建中更换服务地址和 OAuth 回调。
4. 在 Cloudflare 控制台中为此 Worker 添加下表中所需的 Secrets。也可逐项执行 `npx wrangler secret put 变量名 --name orbitrush-api`，通过交互输入值。只在运营环境保存密钥。服务未设置相应配置时会拒绝对应操作。
5. 检查 `https://play.mc1271.dpdns.org/v1/health` 返回的启用标志。分别测试邮件投递、两种第三方登录、不同电脑恢复进度、两个网络加入同一房间及测试账号封禁。健康检查仅反映配置是否存在。生产控制台应另外配置速率限制、请求额度告警和日志脱敏，定期备份 D1。

| 变量 | 用途 |
| --- | --- |
| ADMIN_KEY | 至少 32 个字符的独立随机管理密钥，供管理员工具调用，严禁放入玩家端 |
| OTP_SECRET | 至少 32 个字符的独立随机验证码密钥 |
| RESEND_API_KEY | 限制在已验证发送域的 Resend 发信密钥 |
| MAIL_FROM | 已验证的发件地址 |
| FEEDBACK_TO | 运营方指定的固定建议收件箱，仅在服务端设置。玩家不能指定收件人 |
| PUBLIC_ORIGIN | https://play.mc1271.dpdns.org，末尾无斜杠 |
| GOOGLE_CLIENT_ID、GOOGLE_CLIENT_SECRET | Google Web 应用凭据 |
| MICROSOFT_CLIENT_ID、MICROSOFT_CLIENT_SECRET | Microsoft Entra Web 应用凭据，填写机密的值 |

Google Web 应用需添加回调 `https://play.mc1271.dpdns.org/v1/oauth/callback/google`。Microsoft Entra 应用需支持组织目录和个人 Microsoft 账号，配置 Web 回调 `https://play.mc1271.dpdns.org/v1/oauth/callback/microsoft` 及委托权限 User.Read。仅使用已授权给星环疾航的应用凭据。服务端持有客户端密钥。游戏仅启动默认浏览器并用一次性设备凭证轮询。请勿打开他人发送的登录链接。

## Orbit Pass 通行证

通行证可独立注册、恢复账号和云存档，无需邮箱或第三方授权。沿用现有数据库，无需额外密钥、Cookie 或数据库迁移。`GET /v1/health` 返回 `orbit: true` 表示服务支持通行证。

1. 通过 HTTPS 向 `POST /v1/orbit/register` 提交空 JSON 对象 `{}`。服务端随机生成 32 字节通行证，注册响应包含 `id`、`name`、`avatar`、`token` 和仅此一次返回的 `key`。请立即将这 64 个小写十六进制字符存入个人密码管理器。
2. 在其他设备使用 `POST /v1/orbit/login` 提交只含 `key` 的 JSON 对象。成功时返回同一账号的公开资料和新的 30 天会话令牌。此后用会话令牌访问游戏服务。通行证只用于登录，不能作为会话令牌。
3. 每个 IP 每个整点小时最多注册 12 次、登录 60 次。超限返回 HTTP 429。错误凭证返回 401，封禁返回 403。登录失败不会创建账号。
4. 通行证与邮箱、Google、Microsoft 账号彼此独立。服务仅存储带类型标识的通行证摘要，无法补发原文。拿到通行证的人可以登录该账号。请勿在截图、反馈、工单、请求日志或代码中暴露凭证。退出登录仅撤销当前会话，通行证仍然有效。遗失且没有备份的通行证不能通过邮箱或显示名找回。

## 运行约定

- 邮箱注册和登录共用 6 位验证码，10 分钟内有效，同邮箱 1 分钟至多发 1 封，连续错误 5 次失效。首次登录建立账号。游戏会话有效期 30 天，服务端只保存令牌摘要。邮箱、Google 和 Microsoft 分别建立账号，同名或同邮箱不会自动合并。请始终用相同方式登录。服务端不存储外部登录提供商的访问令牌。
- 公开信息为游戏 ID、显示名和预置头像编号。同一房间的其他玩家会看到这些字段。请避免在显示名和建议中输入敏感信息。个人存档、邮箱和会话标识不会广播。D1 保留账号、存档、举报与处置记录。过期的验证码、授权票据、限流计数和会话每小时自动清理。上线前请公布数据保留期、删除请求与申诉渠道。
- 进度使用 `GET /v1/save` 和 `PUT /v1/save`。上传时带上读取到的 revision 和 JSON 对象 save。服务端通过单条条件 UPDATE 原子更新版本，发生冲突返回 HTTP 409。每份存档不超过 48 KiB。客户端应保留本地副本，冲突时不要盲目重试。
- `POST /v1/feedback` 仅接受登录用户的 message，限 2000 字。返回成功表示邮件服务已接收。举报调用 `POST /v1/report`，传目标 id 字段 target 和 reason。管理员使用独立 Bearer 密钥调用 `GET /v1/admin/reports`，按倒序每页 100 条，可加 `?before=上一页末条编号`。管理员调用 `POST /v1/admin/ban`，发送 target 和布尔值 banned。解封发送 false。封禁立即影响后续账号请求，已连接的房间每 15 秒重新核验。封禁不影响游客离线或局域网。
- `/v1/race?level=0&difficulty=1&region=auto` 通过 WSS 握手的 Authorization 头传递 Bearer 会话。按区域、航线、难度分池。auto、apac、weur、enam 独立排队。自动模式为共享池，指定区域时创建 Durable Object 会向 Cloudflare 提供区域偏好，具体落点与延迟取决于平台、双方网络和距离。两人进入后等待 8 秒，满 8 人立即开始，新增玩家进入下一房间。单人候场上限 3 分钟。客户端约每秒 10 次发送状态，并定期发送 ping。比赛采用客户端模拟和对手快照，服务器限制坐标、资源编号和速率，未实现权威物理或付费竞技反作弊。
- 客户端、WebSocket 和管理工具均不可接收任意网络目标作为登录页面。更换域名时要同步更新客户端编译参数、服务端 PUBLIC_ORIGIN、两个应用的回调与管理工具目标。

