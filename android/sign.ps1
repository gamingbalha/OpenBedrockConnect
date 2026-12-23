# Signs the Android app with your own key, so that phones accept it and its updates.
# apksigner asks for the password itself. This script never sees it.
param(
    [string]$Key = "$env:USERPROFILE\obc-signing-key.jks",
    [string]$Apk
)

function Stop-WithReason([string]$Reason) {
    Write-Host $Reason -ForegroundColor Red
    exit 1
}

$dist = Join-Path (Split-Path $PSScriptRoot) 'dist'
if (-not $Apk) {
    $Apk = Get-ChildItem "$dist\*-unsigned.apk" -ErrorAction SilentlyContinue |
        Sort-Object LastWriteTime | Select-Object -Last 1 -ExpandProperty FullName
}
$java = "$env:ProgramFiles\Android\Android Studio\jbr\bin\java.exe"
$apksigner = "$env:LOCALAPPDATA\Android\Sdk\build-tools\36.0.0\lib\apksigner.jar"

if (-not (Test-Path -LiteralPath $Key -PathType Leaf)) { Stop-WithReason "The signing key is not there: $Key" }
if (-not $Apk -or -not (Test-Path -LiteralPath $Apk -PathType Leaf)) { Stop-WithReason "There is no app to sign. Expected: $dist\open-bedrock-connect-<version>-unsigned.apk" }
if ($Apk -notlike '*-unsigned.apk') { Stop-WithReason "The name of the app must end in -unsigned.apk: $Apk" }
if (-not (Test-Path -LiteralPath $java)) { Stop-WithReason "Android Studio is not installed. Expected: $java" }
if (-not (Test-Path -LiteralPath $apksigner)) { Stop-WithReason "Android's build tools 36.0.0 are not installed. Expected: $apksigner" }

New-Item -ItemType Directory -Force $dist | Out-Null
$name = (Split-Path $Apk -Leaf) -replace '-unsigned\.apk$', '.apk'
$out = Join-Path $dist $name
$tool = '--enable-native-access=ALL-UNNAMED', '-jar', $apksigner

Write-Host "Signing $Apk"
Write-Host 'Type the password of your key and press Enter. Nothing is shown while you type.'
& $java @tool sign --ks $Key --v4-signing-enabled false --out $out $Apk
if ($LASTEXITCODE -ne 0) { Stop-WithReason 'Signing failed. The most likely reason is a wrong password.' }

$check = & $java @tool verify --print-certs $out
if ($LASTEXITCODE -ne 0) { Stop-WithReason "The signed app is not valid. Do not install it: $out" }

Write-Host ''
Write-Host "Done: $out" -ForegroundColor Green
Write-Host "SHA-256 of the app: $((Get-FileHash -LiteralPath $out -Algorithm SHA256).Hash.ToLower())"
$check | Where-Object { $_ -match 'certificate (DN|SHA-256 digest)' } | ForEach-Object { Write-Host $_ }
