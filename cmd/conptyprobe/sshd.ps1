# For now: an ssh server on GitHub's machine, for a key made here, to log in to itself.
$ErrorActionPreference = 'Stop'
if (-not (Get-Service sshd -ErrorAction SilentlyContinue)) {
    Add-WindowsCapability -Online -Name OpenSSH.Server~~~~0.0.1.0 | Out-String
}
Set-Service sshd -StartupType Manual
Start-Service sshd
$keys = "$env:ProgramData\ssh\administrators_authorized_keys"
Copy-Item installed\key.pub $keys
icacls $keys /inheritance:r /grant 'Administrators:F' /grant 'SYSTEM:F'
Get-Service sshd | Out-String
(Get-Item (Get-CimInstance Win32_Service -Filter "Name='sshd'").PathName.Trim('"')).VersionInfo.FileVersion
