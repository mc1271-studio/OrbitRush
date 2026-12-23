# Orbit Rush 1.2.3 运营配置与验收

这份清单供 MC1271 STUDIO 运营者和受托的密码管理工具使用。玩家只需游戏 EXE。运营配置和账号密码不要随游戏分发。请在受信任的设备上登录，使用系统凭据库和服务商的安全表单，不要把令牌、私钥、验证码、恢复密钥或整个配置文件发到聊天、问题区或代码仓库。

## 先确认当前环境

目标服务是 Cloudflare 生产 Worker `orbitrush-api`，自定义域名是 `play.mc1271.dpdns.org`，D1 数据库是 `orbitrush`。沿用该数据库和域名。已经可用的服务不需要重建、清空数据或重置密钥。

在登录页按「检查连接」，也可在 PowerShell 读取公开状态。此步骤不需要管理员登录。

```powershell
Invoke-RestMethod -Method Get -Uri 'https://play.mc1271.dpdns.org/v1/health'
```

`ok` 表示可访问服务，`orbit` 表示支持 Orbit ID。其余标志表示检测到了对应配置，是否可登录或投递需分别实测。管理密钥不通过此接口展示。

## 可分别开通的功能

| 功能 | 准备工作 | 对应的 Worker Secret 名称 |
| --- | --- | --- |
| Google | Web 应用回调设为 `https://play.mc1271.dpdns.org/v1/oauth/callback/google` | GOOGLE_CLIENT_ID、GOOGLE_CLIENT_SECRET |
| Microsoft | Web 回调设为 `https://play.mc1271.dpdns.org/v1/oauth/callback/microsoft`，支持个人与组织账号，委托权限 User.Read | MICROSOFT_CLIENT_ID、MICROSOFT_CLIENT_SECRET |
| 邮箱注册 | Resend 已验证发信地址，授权该域发信 | RESEND_API_KEY、MAIL_FROM，保留原有 OTP_SECRET |
| 建议转发 | 核对原有工作室收件箱，和注册功能共用发信服务 | FEEDBACK_TO，保留现有值 |
| 举报管理 | 在运营者个人 Windows 账户下做首次初始化 | ADMIN_KEY |

已有 `PUBLIC_ORIGIN` 必须为 `https://play.mc1271.dpdns.org`，末尾没有斜杠。Google、Microsoft、邮箱和 Orbit ID 是独立的账号入口。请用原登录方式找回进度。

在 Windows 上安装 Node.js 24 后，保留解压后的 admin 和 cloud 两个相邻目录。

1. 如果有针对本游戏的加密配置包，在可信的本机解锁。运行 `admin\Configure-Providers.cmd`，选择本机 JSON。支持的字段见 [管理说明](admin/README.md)。检查提示中的服务名和字段名。导入只处理认可的字段对，不传整份文件。若格式不同，请直接在对应 Worker 的 Secret 设置中填写。不要把解锁后的文件放到仓库中。
2. 若已有 ADMIN_KEY，请沿用。否则在专用运营电脑上运行 `admin\Initialize-Admin.cmd`，由本人批准 Cloudflare 登录。程序为当前 Windows 用户保存加密的管理凭据。一次只在一台电脑上初始化。若任一步骤中断，先核对云端和本机状态。不要用新凭据覆盖已有值。
3. 账号登录页可取消。后续复查只记录功能状态、HTTP 状态码和测试结果。请勿保存带登录票据的完整 URL、剪贴板内容或含密钥的截图。

## 签名与验收

Windows x64 安装 Go 1.24.2 或兼容的新版本后，在源码根目录运行下列命令。前两步可在未配置云端服务时执行。签名步骤需要系统证书库中可用的代码签名证书、私钥和时间戳服务。脚本不会修改原始 EXE。

```powershell
.\Build-Windows.cmd --no-pause
.\admin\Build-Admin.cmd
.\buildtools\Sign-Windows.ps1 -InputFile .\dist\OrbitRush-1.2.3.exe
.\buildtools\Sign-Windows.ps1 -InputFile .\admin\OrbitAdmin-1.2.2.exe
Get-AuthenticodeSignature .\dist\signed\OrbitRush-1.2.3.exe, .\admin\signed\OrbitAdmin-1.2.2.exe | Select-Object Path,Status
```

- 确认两份签名状态都是 Valid。管理端供工作室内部使用。
- 分别验证首次登录、授权取消、退出后重新登录。只在获授权的测试邮箱中验证验证码与建议收件结果。每次更换设备前等待「已同步」。
- 两名测试玩家选择相同的区域、地图和难度，确认互相能看到头像、显示名与分数。至少在两个不同网络下记录延迟。跨国体验需要单独测试。
- 使用专门的测试账号核对举报、封禁、断线和解封。断开互联网后检查单人、无限和双人局域网。
- 本地测试和模拟登录说明见 [服务文档](cloud/README.md)。不要将测试服务部署到公网。
