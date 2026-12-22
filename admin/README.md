# OrbitAdmin 1.2.2 · 举报管理

供运营者使用。独立的 C# Windows Forms 客户端面向 64 位 Windows 和 .NET Framework 4.8。运行 `Build-Admin.cmd` 编译。请保留同级的 `cloud` 源码目录和锁文件。首次设置另需 Windows PowerShell 5.1 和 Node.js 24 或更高版本。

## 首次设置

1. 如果已配置 `ADMIN_KEY`，直接启动 `OrbitAdmin-1.2.2.exe` 并在密码框中输入原密钥。手动输入仅本次有效，不会保存到磁盘。
2. 如果还没有管理密钥，在运营者本人使用的 Windows 账户中运行 `Initialize-Admin.cmd`。下载的脚本可能受系统策略限制。请先核对来源及代码，再按组织策略允许脚本运行。设置过程无需 Windows 管理员权限。
3. 脚本在缺少 Wrangler 时用相邻的 `cloud/package-lock.json` 执行 `npm ci`，调用本地 Wrangler。已有 OAuth 会话可直接使用，缺少会话时在浏览器登录 Cloudflare。请勿设置覆盖 OAuth 的 API 密钥或令牌环境变量。
4. 脚本核对活动区域 `mc1271.dpdns.org` 以及 `play.mc1271.dpdns.org` 对应的生产 Worker `orbitrush-api`。本机文件或云端同名密钥已存在时会停止。Cloudflare 密钥写入接口也能更新已有值，**首次设置只运行一份，期间暂停其他电脑的初始化、服务部署和密钥变更**。脚本会在写入前再次检查云端。
5. 生成的 32 字节随机密钥先由 Windows 当前用户 DPAPI 加密保存到 `%LOCALAPPDATA%\MC1271\OrbitRushAdmin\admin.dpapi`，随后经 HTTPS 注册为 Worker 的 `ADMIN_KEY`。脚本不打印密钥。不要上传该文件、复制到游戏目录或提交到 GitHub。
6. 用同一个 Windows 用户启动管理工具，密钥会以掩码显示。点「刷新记录」验证权限。如果注册超时，先保留加密文件并尝试刷新，检查 Workers 设置是否已有该密钥。仅在确认云端没有创建密钥后，才将原文件移至私密备份位置并重新设置。已有密钥的恢复或轮换须由运营者单独处理。

## 处理举报

点「刷新记录」查看最新 100 条，点「上一批举报」翻阅历史。核实举报、公开名字和唯一账号 ID 后，点击「封禁账号」或「解除封禁」，再次确认。断线后先刷新检查处理结果。D1 的 `moderation` 表保存操作记录。封禁影响该账号的在线服务，游客和局域网仍可游玩。

程序只连接 `https://play.mc1271.dpdns.org/v1/admin/`，不跟随重定向。不要在共用 Windows 用户下设置。可用 `buildtools/Sign-Windows.ps1` 为管理员程序签名。

## English · Operator setup

Build with `Build-Admin.cmd` on Windows x64 with .NET Framework 4.8. Keep the sibling `cloud` directory and its package lock. One-time enrollment requires Windows PowerShell 5.1 and Node.js 24 or later.

1. If the Worker already has an `ADMIN_KEY`, enter that key manually in the masked field of `OrbitAdmin-1.2.2.exe`. Manual entries last for this session only.
2. For a new service, review the scripts and run `Initialize-Admin.cmd` under the operator’s private Windows account. Follow your organization’s policy on downloaded scripts. No elevation is needed. The script installs missing dependencies with `npm ci` and runs the project’s Wrangler. Use an existing Cloudflare OAuth session or complete the browser login. Remove environment-based authentication overrides first.
3. Enrollment checks the active `mc1271.dpdns.org` zone, exact production binding of `play.mc1271.dpdns.org` to `orbitrush-api`, and the Worker secret inventory. Existing local records and existing remote keys stop setup. **Use a single operator and pause competing deployments or secret edits.** Cloudflare’s secret PUT can update an existing value. A second inventory check helps detect concurrent changes.
4. The script first saves a fresh 32-byte random key with Windows current-user DPAPI at `%LOCALAPPDATA%\MC1271\OrbitRushAdmin\admin.dpapi`, then registers it over HTTPS. Keep this file private and out of source control. Start the tool as the same Windows user. Refresh to verify the masked key.
5. If registration times out, keep the encrypted file, try refreshing, and check the Worker’s secret list before retrying. Only if the remote key is confirmed absent should you move the local record to a private backup location and repeat setup. Recovery and rotation of existing keys are separate operator tasks.

Refresh lists the latest 100 reports. Use the previous batch button for older items. Review the report, player name and account ID before confirming a ban or unban. Refresh after interrupted requests. D1 stores moderation events in `moderation`. Bans affect that account’s online services. Guest and LAN play remain available. The client uses a fixed HTTPS endpoint with redirects disabled.

## 可选的登录与邮件配置

管理员可运行 `Configure-Providers.cmd`。请先在可信的 Windows 电脑上自行解锁配置包，只选择为本游戏授权的 JSON 文件。Google 和 Microsoft 的 Web 回调需预先设为 [服务说明](../cloud/README.md) 中的地址。请勿把配置文件、口令或密钥发送至聊天、上传仓库或放入源码目录。

脚本复用 Cloudflare 登录并核对生产域名。它只识别以下成对的字段，大小写不敏感。可只提供其中一组。发件地址须是经过验证的纯邮箱地址。脚本忽略其他字段，含 Cloudflare 凭据。它不会将整个文件上传或打印值。

| 服务 | 顶层字段 | 可替代的嵌套字段 |
| --- | --- | --- |
| Google | GOOGLE_CLIENT_ID / GOOGLE_CLIENT_SECRET | google.clientId / google.clientSecret |
| Microsoft | MICROSOFT_CLIENT_ID / MICROSOFT_CLIENT_SECRET | microsoft.clientId / microsoft.clientSecret |
| Resend | RESEND_API_KEY / MAIL_FROM | resend.apiKey / resend.from |

请核对显示的字段名。只在确认后写入未配置的完整组合。没有匹配的字段或组合不完整时会停止。云端某组中已有任意字段会跳过该组。部署时避免并发更新。中途断网请在 Cloudflare 检查是否有部分成功的配置。设置后应实际验证登录和投递。

For optional providers, run `Configure-Providers.cmd` on a trusted operator PC with a locally unlocked JSON file. Use only credentials approved for this game. Match the callback URLs in the cloud guide. Review the names before submitting. Incomplete or unsupported layouts require manual configuration. Confirm delivery and provider sign-in after provisioning.

配置导入要求云端已设置 PUBLIC_ORIGIN。邮箱验证码还需要 OTP_SECRET，建议投递还需要 FEEDBACK_TO。若一对字段只写入了一个，再次导入会跳过这组，请在 Cloudflare 的对应 Worker 中单独补齐缺少的字段。禁止使用同一密钥同时充当多个用途。
