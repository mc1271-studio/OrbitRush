# Orbit Rush 1.2.3

A Windows x64 3D arcade flight game by MC1271 STUDIO. Pick one of 10 aircraft, collect stars on six routes and try 18 different liveries. Find the hidden memory shards to unlock the story archive.

[MC1271 STUDIO official homepage](https://mc1271.dpdns.org/) · [PC game downloads](https://mc1271.dpdns.org/pc-downloads?lang=en).

Email sign-in uses the Cloudflare free pilot for verified recipients only. Google test audiences and Microsoft organization policies may restrict third-party login.

## Play

Start the game, press Enter to skip the studio intro, and choose **Play now** for offline play. Click the language in the upper right to switch to English. Use WASD or arrows to steer, hold Space to fire, and press Shift to shield at full energy. Esc pauses, F11 toggles fullscreen, M toggles sound. On slower CPUs start at 720p. You can enable 1080p in Settings.

- Campaign, endless flight and two-player LAN work without an account. Both LAN players should use 1.2 on a trusted network. Connect with the host's private IPv4 address and four-digit code. Guest data stays on this PC.
- Choose **Orbit ID** to create a pilot and set your public name and avatar. The game protects your login key with Windows DPAPI under your current Windows account. From the pilot center, choose **Orbit ID → Show key**. Save both rows in order as a single 64-character key in a password manager. Never share the key. The server cannot reissue it. Import the key to restore your profile on a new PC. Back up the previous key before importing. Signing out leaves the encrypted local key on this PC. Use a private Windows account.
- The current Windows user protects the remembered session with DPAPI. Restarting validates the account and retrieves its own save. Server sessions expire after up to 30 days; logout or account switching removes the remembered session. A temporary network outage retains the encrypted record so a later launch can retry. Do not share Windows user profiles.
- Email codes, Google and Microsoft sign-in and feedback delivery require separate operator setup. Click your profile in the main menu to sign in when enabled. Each sign-in method creates a separate profile. New accounts start with independent progress and preferences. Existing accounts load their own saves. Switch account saves current progress before returning to sign-in; a failed save prevents switching. Your display name and avatar are public to room participants.
- Online races match 2–8 players by region, course and difficulty. The client sends flight snapshots and smooths other ships' movement. Results are client-reported. The room is suited to casual matches. Choose a nearby region to reduce typical latency.
- The pilot center provides feedback and reporting. Save conflicts let you keep local or cloud progress. Wait for the synced indicator before switching computers. Cloud sync restores long-term progress, not an in-flight checkpoint.
- The default service is [play.mc1271.dpdns.org](https://play.mc1271.dpdns.org/v1/health). Check its health flags for available sign-in providers. The source package includes a local test environment and does not provision a live service automatically.

Select **Check connection** to inspect sign-in and mail settings. The check is anonymous and runs on demand. Email, code and feedback submissions first check whether the service is configured. Select **Play now** for an offline start.

## Build

Use Go 1.24.2 or a compatible later release. Run Build-Windows.cmd to test and build with vendored dependencies. The Windows binary links the C++17 SIMD module statically. The separate admin application uses .NET Framework 4.8 and Windows Forms. Refer to [the project guide](README.md) for the engine, language resources, tests and reproduction steps, [server operations](cloud/README.md) for deployment and [moderation](admin/README.md) for the admin UI.

The studio intro was provided by MC1271 STUDIO. See assets and vendor for font and dependency licenses. Keep private keys, certificates, tokens, personal saves and operator settings outside the public repository.

