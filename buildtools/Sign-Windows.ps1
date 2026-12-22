# Signing uses a local Windows code-signing key. Never export a private key to this repository.
[CmdletBinding()]
param(
 [Parameter(Mandatory=$true)][string]$InputFile,
 [string]$Thumbprint,
 [string]$TimeStampServer = 'http://timestamp.digicert.com'
)
$ErrorActionPreference = 'Stop'
$exe = (Resolve-Path -LiteralPath $InputFile).Path
if ([IO.Path]::GetExtension($exe) -ine '.exe') {throw 'Select a Windows executable.'}
$now = Get-Date
$certs = @(Get-ChildItem Cert:\CurrentUser\My, Cert:\LocalMachine\My -CodeSigningCert |
 Where-Object { $_.HasPrivateKey -and $_.NotBefore -le $now -and $_.NotAfter -gt $now })
if ($Thumbprint) {
 $certs = @($certs | Where-Object { $_.Thumbprint -eq $Thumbprint.Replace(' ','') })
}
if ($certs.Count -ne 1) {
 $certs | Select-Object Subject, Thumbprint, NotAfter | Format-Table | Out-Host
 throw 'Select one installed code signing certificate with -Thumbprint. No changes were made.'
}
$folder = Join-Path ([IO.Path]::GetDirectoryName($exe)) 'signed'
New-Item -Path $folder -ItemType Directory -Force | Out-Null
$dest = Join-Path $folder ([IO.Path]::GetFileName($exe))
if (Test-Path -LiteralPath $dest) {throw 'Output already exists. Preserve it before signing a new copy.'}
$temp = Join-Path $folder (([Guid]::NewGuid().ToString('N')) + '.exe')
try {
 Copy-Item -LiteralPath $exe -Destination $temp
 $signed = Set-AuthenticodeSignature -FilePath $temp -Certificate $certs[0] -HashAlgorithm SHA256 -TimestampServer $TimeStampServer
 $check = Get-AuthenticodeSignature -FilePath $temp
 if ($check.Status -ne 'Valid' -or $check.SignerCertificate.Thumbprint -ne $certs[0].Thumbprint -or !$check.TimeStamperCertificate) {
  throw ('Signature could not be verified. ' + $signed.StatusMessage)
 }
 Move-Item -LiteralPath $temp -Destination $dest
 Write-Output $dest
} finally {
 if (Test-Path -LiteralPath $temp) {Remove-Item -LiteralPath $temp}
}
