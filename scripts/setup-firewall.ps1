# ViteDrop Windows Firewall Setup Script
# Run as Administrator to allow LAN TCP (45870) and UDP discovery (45871) on Private/Domain networks.

$ErrorActionPreference = "Stop"

$isAdmin = ([Security.Principal.WindowsPrincipal] [Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole(
    [Security.Principal.WindowsBuiltInRole]::Administrator
)

if (-not $isAdmin) {
    Write-Host "ERROR: Please run PowerShell as Administrator to add Windows Firewall rules." -ForegroundColor Red
    Write-Host "Example: Right-click PowerShell -> Run as administrator, then run this script again." -ForegroundColor Yellow
    exit 1
}

$rules = @(
    @{
        Name        = "ViteDrop LAN TCP (45870)"
        Protocol    = "TCP"
        LocalPort   = 45870
        Description = "Allow ViteDrop HTTP/WebSocket file & clipboard transfer on local network."
    },
    @{
        Name        = "ViteDrop LAN UDP (45871)"
        Protocol    = "UDP"
        LocalPort   = 45871
        Description = "Allow ViteDrop UDP discovery responder on local network."
    }
)

foreach ($rule in $rules) {
    $existing = Get-NetFirewallRule -DisplayName $rule.Name -ErrorAction SilentlyContinue
    if ($existing) {
        Remove-NetFirewallRule -DisplayName $rule.Name
    }
    New-NetFirewallRule `
        -DisplayName $rule.Name `
        -Direction Inbound `
        -Action Allow `
        -Protocol $rule.Protocol `
        -LocalPort $rule.LocalPort `
        -Profile Private,Domain `
        -Description $rule.Description | Out-Null

    Write-Host "Added firewall rule: $($rule.Name)" -ForegroundColor Green
}

Write-Host "ViteDrop firewall setup complete." -ForegroundColor Cyan
