# OrbitRush 1.2.2 — Transactional email providers (isolated development candidate)

This local candidate retains the MC1271 mail adapter and the Google/Microsoft redirect fix. No provider has been provisioned or deployed by this change. No real emails have been sent.

## Configuration

Worker secrets: OTP_SECRET (at least 32 characters), the selected provider's key if required, MAIL_PILOT_ALLOWLIST (comma-separated exact approved recipients; at most 20), FEEDBACK_TO (fixed administrator address if feedback enabled). Never put real addresses or secrets in GitHub or clients. The existing Google/Microsoft OAuth secrets are unchanged.

### Cloudflare native email (pilot)
- MAIL_PROVIDER=cloudflare
- MAIL_MODE=pilot (default)
- MAIL_PILOT_ALLOWLIST=private secret listing approved verified recipient addresses.
- The code uses verify@notify.mc1271.dpdns.org exclusively. The domain must be onboarded for Cloudflare Email Sending and associated DNS records reviewed before sending.
- Add a private production configuration send_email binding named EMAIL with allowed_sender_addresses set to that sender and allowed_destination_addresses set to only the privately approved verified destinations. Example snippet in README only, not an active production setting:

  {"send_email":[{"name":"EMAIL","allowed_sender_addresses":["verify@notify.mc1271.dpdns.org"],"allowed_destination_addresses":["pilot@example.test"]}]}

- Official documentation: https://developers.cloudflare.com/email-service/api/send-emails/workers-api/ and https://developers.cloudflare.com/email-service/configuration/send-bindings/.
- The Workers Free plan sends only to verified destination addresses in the account. A production unrestricted service requires the appropriate paid plan and separate authorization. A proper production bind removes only the destination restriction, preserves the sender restriction, and explicitly configures MAIL_MODE=public plus MAIL_PUBLIC_ENABLED=yes. A public setting is invalid without the affirmative flag.
- Do not use remote:true during local tests. https://developers.cloudflare.com/email-service/observability/local-development/sending/

### Optional Brevo
- MAIL_PROVIDER=brevo, BREVO_API_KEY=private secret, MAIL_FROM=approved verified sender address, MAIL_MODE=pilot, MAIL_PILOT_ALLOWLIST=private list.
- Uses https://api.brevo.com/v3/smtp/email with API key header, fixed text-only templates. The documented Free plan includes 300 daily emails. Sender/domain validation and transactional access need provider verification; this does not assert acceptance of the user's free dpdns.org subdomain.
- https://developers.brevo.com/reference/send-transac-email ; https://help.brevo.com/hc/en-us/articles/208580669
- No account signup, payment, or key creation has been performed. Public mode requires the same explicit enable flags after authorization.

### Legacy providers
- MAIL_PROVIDER=mc1271, MC1271_MAIL_KEY=private secret (sends only structured otp/feedback to fixed HTTPS service; authentication independent).
- MAIL_PROVIDER=resend (default), RESEND_API_KEY and MAIL_FROM. The adapters retain strict rendered templates. Provider routing never falls back to another provider on failure.
- FEEDBACK_TO is fixed server-side for all providers. CF and Brevo pilot mode additionally requires FEEDBACK_TO to be within its exact allowlist. MC1271 mail server independently fixes the address.

## Behavior
POST /v1/email/start returns HTTP 200 {"ok":true,"status":"queued"} only after the selected provider accepts the send request. Queue acceptance is not inbox delivery. A provider rejection returns 502 and removes the matching OTP; it never logs provider messages containing credentials/addresses. Only a correct valid unexpired 6-digit code can log in through POST /v1/email/verify. D1 atomically consumes a valid code once; 5 wrong attempts lock it, expiry 10 minutes. API body is not a generic relay: no arbitrary sender, recipient (feedback), subject, attachment, or raw message. App-scoped OTP sender, content, and strictly bounded feedback text are fixed templates. OTP verification requires configured provider and permitted email in pilot mode.

D1 fixed-window limits apply globally across Worker edges: combined email + feedback at most 20/minute and 100/day, feedback at most 20/day, pre-existing IP, recipient, per-account, per-actor and OTP verification limits unchanged. Counts include provider rejections to bound spend/abuse; fixed-window boundary permits bursts across time boundaries. Logs disabled; no email plaintext or OTP value stored in D1, only email-derived principal digest and OTP HMAC. Provider necessarily receives target address and content. Verify genuine inbox delivery separately with an authorized test inbox. No beta/public production changes were made here.

## Isolated testing
node test/mail-adapter.mjs
node test/integration.mjs --mc1271-mail
node test/integration.mjs --native-mail
node test/integration.mjs --brevo-mail
node test/integration.mjs

Native integration uses test/native-mail-worker.mjs to simulate the EMAIL.send binding via Miniflare's blocked-by-default outboundService fixture; it is not included in production modules. REST providers are also mocked with example.test addresses. No actual mail, OAuth or other Internet request occurs.

Windows Miniflare native D1 currently fails initialization before app execution, independently reproduced on CREATE TABLE t (k TEXT). As a fallback run node test/mail-flow-miniflare.mjs. It exercises the full email HTTP routes on Miniflare with a SQLite-backed D1 fixture over an intercepted outbound service and all four mail-provider mocks. This is not a genuine D1 / full race / cloud test. See MAIL-TESTS.txt.
