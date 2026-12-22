# Windows PowerShell 5.1. This is operator-only enrollment, never run by the game.
# Run once, with no other writers deploying or editing the worker during setup.
param([switch]$Providers)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$phase = 'Windows prerequisites'
$client = $null
$lock = $null
$rng = $null
$random = $null
$keyBytes = $null
$failed = $false
$env:WRANGLER_WRITE_LOGS = 'false'
$env:WRANGLER_SEND_METRICS = 'false'
$env:WRANGLER_LOG_SANITIZE = 'true'
$env:WRANGLER_LOG = 'log'

function Get-OrbitOAuth {
    # Capture stdout privately. Never print raw output, even on invalid JSON.
    $start = New-Object System.Diagnostics.ProcessStartInfo
    $start.FileName = Join-Path $env:SystemRoot 'System32\cmd.exe'
    $start.WorkingDirectory = $cloud
    $start.Arguments = '/d /c .\node_modules\.bin\wrangler.cmd auth token --json'
    $start.UseShellExecute = $false
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $start.CreateNoWindow = $true
    $proc = [Diagnostics.Process]::Start($start)
    try {
        $stdout = $proc.StandardOutput.ReadToEndAsync()
        $stderr = $proc.StandardError.ReadToEndAsync()
        if (-not $proc.WaitForExit(45000)) {
            $proc.Kill()
            throw 'Wrangler timed out'
        }
        if ($proc.ExitCode -ne 0) { return $null }
        $parsed = ConvertFrom-Json -InputObject ($stdout.GetAwaiter().GetResult())
        if ($parsed.type -cne 'oauth' -or [string]::IsNullOrWhiteSpace($parsed.token)) {
            throw 'Only Wrangler OAuth credentials are accepted'
        }
        return $parsed.token
    } finally { $proc.Dispose() }
}

function Invoke-OrbitCloud([string]$Route, [string]$Payload) {
    # All paths are generated below from literals and validated 32-hex IDs.
    $address = 'https://api.cloudflare.com/client/v4/' + $Route
    $content = $null
    $response = $null
    try {
        if ($Payload) {
            $content = [Net.Http.StringContent]::new($Payload,[Text.Encoding]::UTF8,'application/json')
            $response = $client.PutAsync($address,$content).GetAwaiter().GetResult()
        } else {
            $response = $client.GetAsync($address).GetAwaiter().GetResult()
        }
        if (-not $response.IsSuccessStatusCode) { throw 'Cloudflare HTTP failure' }
        $data = ConvertFrom-Json -InputObject ($response.Content.ReadAsStringAsync().GetAwaiter().GetResult())
        if ($data.success -ne $true -or $null -eq $data.result) { throw 'Incomplete API response' }
        return $data
    } finally {
        if ($response) { $response.Dispose() }
        if ($content) { $content.Dispose() }
    }
}

function Get-OrbitSettings($cfg) {
    if ($cfg -isnot [PSCustomObject]) { throw 'Expected a single JSON object' }
    $values = @{}
    foreach ($provider in @('GOOGLE','MICROSOFT','RESEND')) {
        $nested = $cfg.$provider
        $names = if ($provider -eq 'RESEND') { @('RESEND_API_KEY','MAIL_FROM') } else { @(($provider + '_CLIENT_ID'), ($provider + '_CLIENT_SECRET')) }
        $fields = if ($provider -eq 'RESEND') { @('apiKey','from') } else { @('clientId','clientSecret') }
        for ($i=0; $i -lt 2; $i++) {
            $name = $names[$i]
            $alternate = $fields[$i]
            $v = $cfg.$name
            if ($null -ne $nested -and $null -ne $nested.$alternate) {
                if ($null -ne $v) { throw 'Ambiguous provider fields' }
                $v = $nested.$alternate
            }
            if ($null -eq $v) { continue }
            if ($v -isnot [string] -or $v.Length -lt 6 -or $v.Length -gt 2048 -or $v -match '[\x00-\x1f\x7f]' -or $v.Trim() -cne $v) { throw 'Invalid provider entry' }
            if ($name -eq 'MAIL_FROM' -and $v -notmatch '^[^\s<>@]+@[^\s<>@]+\.[^\s<>@]+$') { throw 'Invalid sender address' }
            $values[$name] = $v
        }
        if ($values.ContainsKey($names[0]) -xor $values.ContainsKey($names[1])) { throw 'Incomplete credential pair' }
    }
    return $values
}

function Get-OrbitSecretList {
    $list = Invoke-OrbitCloud $secretRoute
    if ($list.result -isnot [array] -or $list.result_info.total_pages -gt 1 -or
        $list.result_info.total_count -gt $list.result.Count) { throw 'Incomplete Worker secret inventory' }
    foreach ($item in $list.result) {
        if ([string]::IsNullOrWhiteSpace($item.name)) { throw 'Invalid secret inventory' }
    }
    return $list
}

function Test-OrbitAdminPresent {
    $list = Get-OrbitSecretList
    return ($list.result.name -contains 'ADMIN_KEY')
}

try {
    Add-Type -AssemblyName System.Security
    Add-Type -AssemblyName System.Net.Http
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    $dir = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'MC1271\OrbitRushAdmin'
    [void][IO.Directory]::CreateDirectory($dir)
    $path = Join-Path $dir 'admin.dpapi'
    $lock = [IO.File]::Open((Join-Path $dir 'setup.lock'),'OpenOrCreate','ReadWrite','None')
    if (-not $Providers -and [IO.File]::Exists($path)) {
        Write-Host 'A local enrollment already exists. Open OrbitAdmin and refresh. Nothing changed.'
        return
    }
    $phase = 'local Wrangler installation (Node.js 24+ and the sibling cloud folder are required)'
    $cloud = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..\cloud'))
    $wrangler = Join-Path $cloud 'node_modules\.bin\wrangler.cmd'
    Push-Location -LiteralPath $cloud
    try {
        if (-not [IO.File]::Exists($wrangler)) {
            & npm.cmd ci --no-audit --no-fund
            if ($LASTEXITCODE -ne 0) { throw 'npm failed' }
        }
        $phase = 'Cloudflare OAuth (use Wrangler login and unset API key/token overrides)'
        $oauth = Get-OrbitOAuth
        if (-not $oauth) {
            & $wrangler login --use-keyring --scopes account:read user:read zone:read workers_scripts:write
            if ($LASTEXITCODE -ne 0) { throw 'Login failed' }
            $oauth = Get-OrbitOAuth
        }
        if (-not $oauth) { throw 'Missing OAuth session' }
    } finally { Pop-Location }

    $handler = [Net.Http.HttpClientHandler]::new()
    $handler.AllowAutoRedirect = $false
    $handler.UseCookies = $false
    $client = [Net.Http.HttpClient]::new($handler)
    $client.Timeout = [TimeSpan]::FromSeconds(30)
    $client.DefaultRequestHeaders.Authorization = [Net.Http.Headers.AuthenticationHeaderValue]::new('Bearer',$oauth)
    $oauth = $null

    $phase = 'verifying the exact active zone mc1271.dpdns.org'
    $zones = Invoke-OrbitCloud 'zones?name=mc1271.dpdns.org&status=active'
    if ($zones.result.Count -ne 1 -or $zones.result_info.total_pages -gt 1) { throw 'Zone not unique' }
    $zone = $zones.result[0]
    $account = $zone.account.id
    if ($zone.name -cne 'mc1271.dpdns.org' -or $zone.status -cne 'active' -or
        $zone.id -cnotmatch '^[a-f0-9]{32}$' -or $account -cnotmatch '^[a-f0-9]{32}$') { throw 'Unexpected zone' }

    $phase = 'verifying play.mc1271.dpdns.org belongs to the production orbitrush-api Worker'
    $domains = Invoke-OrbitCloud "accounts/$account/workers/domains?hostname=play.mc1271.dpdns.org"
    $matchesFound = @($domains.result | Where-Object { $_.hostname -ceq 'play.mc1271.dpdns.org' })
    if ($matchesFound.Count -ne 1 -or $matchesFound[0].service -cne 'orbitrush-api' -or
        $matchesFound[0].zone_id -cne $zone.id -or $matchesFound[0].environment -cne 'production') { throw 'Wrong domain' }

    $secretRoute = "accounts/$account/workers/scripts/orbitrush-api/secrets"
    if ($Providers) {
        $phase = 'choosing an unlocked JSON file for Orbit Rush'
        Add-Type -AssemblyName System.Windows.Forms
        $picker = [Windows.Forms.OpenFileDialog]::new()
        $picker.Title = 'Select an unlocked Orbit Rush provider configuration'
        $picker.Filter = 'Orbit Rush settings (*.json)|*.json'
        $picker.CheckFileExists = $true
        try {
            if ($picker.ShowDialog() -ne [Windows.Forms.DialogResult]::OK) { return }
            $inputFile = [IO.FileInfo]::new($picker.FileName)
            if ($inputFile.Length -gt 262144 -or $inputFile.Extension -ine '.json') { throw 'Invalid file' }
            $cfg = ConvertFrom-Json -InputObject ([IO.File]::ReadAllText($inputFile.FullName))
        } finally { $picker.Dispose() }
        $phase = 'checking supported credentials (see admin/README.md)'
        if ($cfg.PSObject.Properties['PUBLIC_ORIGIN'] -and $cfg.PUBLIC_ORIGIN -cne 'https://play.mc1271.dpdns.org') { throw 'Different project' }
        $values = Get-OrbitSettings $cfg
        if (-not $values.Count) { throw 'No entries' }
        $existing = (Get-OrbitSecretList).result
        if ($existing -isnot [array]) { throw 'Check secrets' }
        $pending = @()
        foreach ($prefix in @('GOOGLE_','MICROSOFT_','RESEND_')) {
            $pair = @($values.Keys | Where-Object { $_.StartsWith($prefix) })
            if ($prefix -eq 'RESEND_' -and $pair.Count) { $pair += 'MAIL_FROM' }
            if ($pair.Count -eq 2) {
                if (@($pair | Where-Object { $existing.name -contains $_ }).Count) {
                    Write-Host "Skipping $prefix group because at least one secret already exists."
                } else { $pending += $pair }
            }
        }
        if (-not $pending.Count) { Write-Host 'No new credential groups to configure.'; return }
        $note = "Only use credentials authorized for Orbit Rush and the callbacks in cloud/README.md. Set these fields for orbitrush-api at play.mc1271.dpdns.org?  " + ($pending -join ', ')
        if ([Windows.Forms.MessageBox]::Show($note,'Orbit Rush',[Windows.Forms.MessageBoxButtons]::YesNo,[Windows.Forms.MessageBoxIcon]::Question,[Windows.Forms.MessageBoxDefaultButton]::Button2) -ne [Windows.Forms.DialogResult]::Yes) { return }
        foreach ($field in $pending) {
            $phase = "setting $field (check Worker settings for partial updates)"
            $fresh = (Get-OrbitSecretList).result
            if ($fresh -isnot [array] -or $fresh.name -contains $field) { throw 'Concurrent update' }
            $payload = ConvertTo-Json -Compress -InputObject @{name=$field;type='secret_text';text=$values[$field]}
            $saved = Invoke-OrbitCloud $secretRoute $payload
            if ($saved.result.name -cne $field) { throw 'Unconfirmed' }
            Write-Host "Configured $field"
        }
        Write-Host 'Verify the callbacks and mail delivery separately. No key values are displayed.'
        return
    }
    $phase = 'checking for an existing ADMIN_KEY'
    if (Test-OrbitAdminPresent) {
        Write-Host 'ADMIN_KEY already exists. Use your existing key in OrbitAdmin. Nothing changed.'
        return
    }
    $phase = 'creating a protected key for this Windows user'
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    $random = New-Object byte[] 32
    $rng.GetBytes($random)
    $key = [BitConverter]::ToString($random).Replace('-','').ToLowerInvariant()
    $keyBytes = [Text.Encoding]::ASCII.GetBytes($key)
    $context = [Text.Encoding]::ASCII.GetBytes('MC1271/OrbitRushAdmin/play.mc1271.dpdns.org/v1')
    $encrypted = [Security.Cryptography.ProtectedData]::Protect($keyBytes,$context,[Security.Cryptography.DataProtectionScope]::CurrentUser)
    $temp = Join-Path $dir ([IO.Path]::GetRandomFileName())
    $stream = [IO.File]::Open($temp,'CreateNew','Write','None')
    try {
        $stream.Write($encrypted,0,$encrypted.Length)
        $stream.Flush($true)
    } finally { $stream.Dispose() }
    try {
        $phase = 'rechecking the Worker secret inventory'
        if (Test-OrbitAdminPresent) { throw 'Already enrolled elsewhere' }
        [IO.File]::Move($temp,$path)
    } finally {
        if ([IO.File]::Exists($temp)) { [IO.File]::Delete($temp) }
    }
    $phase = 'registering ADMIN_KEY (keep the local encrypted file and verify in OrbitAdmin before any retry)'
    $payload = ConvertTo-Json -Compress -InputObject @{name='ADMIN_KEY';type='secret_text';text=$key}
    $saved = Invoke-OrbitCloud $secretRoute $payload
    if ($saved.result.name -cne 'ADMIN_KEY' -or -not (Test-OrbitAdminPresent)) { throw 'Unconfirmed' }
    Write-Host 'Enrolled. Open OrbitAdmin under the same Windows user and refresh to verify.'
} catch {
    # Never dump HTTP request bodies, credentials, exception text or raw CLI output.
    [Console]::Error.WriteLine("Setup stopped while $phase.")
    $failed = $true
} finally {
    if ($random) { [Array]::Clear($random,0,$random.Length) }
    if ($keyBytes) { [Array]::Clear($keyBytes,0,$keyBytes.Length) }
    $key = $null
    $payload = $null
    $oauth = $null
    if ($rng) { $rng.Dispose() }
    if ($client) { $client.Dispose() }
    if ($lock) { $lock.Dispose() }
}
if ($failed) { exit 1 }
