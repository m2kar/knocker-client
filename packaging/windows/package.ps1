param(
    [Parameter(Mandatory)] [string] $Tag,
    [Parameter(Mandatory)] [ValidateSet("amd64", "arm64")] [string] $Arch
)

$ErrorActionPreference = "Stop"
$PSNativeCommandUseErrorActionPreference = $true
$numericVersion = $Tag.Substring(1)
$wixArch = if ($Arch -eq "amd64") { "x64" } else { "arm64" }
$work = Join-Path $env:RUNNER_TEMP "knocker-windows-$Arch"
New-Item -ItemType Directory -Force -Path $work, dist | Out-Null
$icon = Join-Path $work "knocker-client.ico"
$exe = Join-Path $work "knocker-client.exe"

python packaging/windows/icon.py $icon
$resourceArgs = @(
    "simply", "--arch", "$Arch", "--out", "resource", "--icon", "$icon", "--manifest", "cli",
    "--product-version", "$numericVersion", "--file-version", "$numericVersion",
    "--file-description", "Knocker Client", "--product-name", "Knocker Client",
    "--copyright", "Copyright Knocker Client contributors", "--original-filename", "knocker-client.exe"
)
go-winres @resourceArgs

$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = $Arch
go build -trimpath -ldflags "-s -w -X main.version=$Tag" -o $exe .
if ($Arch -eq "amd64" -and (& $exe --version) -ne "knocker-client $Tag") {
    throw "The version embedded in the executable is incorrect."
}

# Sign the executable before WiX packages it, and the MSI afterwards, where certificates are available.
$wixArgs = @(
    "build", "-arch", "$wixArch", "-ext", "WixToolset.UI.wixext",
    "-d", "ProductVersion=$numericVersion", "-d", "IconPath=$icon", "-d", "ExecutablePath=$exe",
    "-out", "dist/knocker-client-windows-$Arch.msi", "packaging/windows/KnockerClient.wxs"
)
wix @wixArgs
