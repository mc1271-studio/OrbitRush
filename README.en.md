# Orbit Rush 1.2.0

A Windows x64 3D arcade flight game by MC1271 STUDIO. Pick one of 10 aircraft, collect stars on six routes and try 18 different liveries. Find the hidden memory shards to unlock the story archive.

## Play

Start the game, press Enter to skip the studio intro, and choose **Play now** for offline play. Click the language in the upper right to switch to English. Use WASD or arrows to steer, hold Space to fire, and press Shift to shield at full energy. Esc pauses, F11 toggles fullscreen, M toggles sound. On slower CPUs start at 720p. You can enable 1080p in Settings.

- Campaign, endless flight and two-player LAN work without an account. Both LAN players should use 1.2 on a trusted network. Connect with the host's private IPv4 address and four-digit code. Guest data stays on this PC.
- Click your profile in the main menu to sign in with a one-time email code, Google or Microsoft. Each sign-in method creates a separate profile. A new account can inherit local guest progress. Existing accounts load their own saves. Your display name and avatar are public to room participants.
- Online races match 2–8 players by region, course and difficulty. The client sends flight snapshots and smooths other ships' movement. Results are client-reported. The room is suited to casual matches. Choose a nearby region to reduce typical latency.
- The pilot center provides feedback and reporting. Save conflicts let you keep local or cloud progress. Wait for the synced indicator before switching computers. Cloud sync restores long-term progress, not an in-flight checkpoint.
- Online features require a configured backend at play.mc1271.dpdns.org. The source package includes a local test environment and does not provision a live service automatically.

## Build

Use Go 1.24.2 or a compatible later release. Run Build-Windows.cmd to test and build with vendored dependencies. The Windows binary links the C++17 SIMD module statically. The separate admin application uses .NET Framework 4.8 and Windows Forms. Refer to [the project guide](README.md) for the engine, language resources, tests and reproduction steps, [server operations](cloud/README.md) for deployment and [moderation](admin/README.md) for the admin UI.

The studio intro was provided by MC1271 STUDIO. See assets and vendor for font and dependency licenses. Keep private keys, certificates, tokens, personal saves and operator settings outside the public repository.
