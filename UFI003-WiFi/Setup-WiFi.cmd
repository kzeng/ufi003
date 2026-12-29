@echo off
setlocal
title UFI003 WiFi - USB
pushd "%~dp0" || exit /b 1
chcp 65001 >nul
set "UFI_CHECK=no"
if /i "%~1"=="--check" set "UFI_CHECK=yes"
echo UFI003 - WiFi setup over USB
echo First password: Debian user. WiFi password: only when asked after selecting a network.
powershell.exe -NoLogo -NoProfile -Command "$ErrorActionPreference='Stop'; if ((Get-FileHash -LiteralPath '.\known_hosts').Hash -ne '39A00EAE35DDD05EE15D389B4D78A7A4B137128697AE6E6DC5E8E46A84DC25A6'){throw 'Board host key file mismatch'}; $raw=[IO.File]::ReadAllBytes((Resolve-Path '.\wifi.sh').Path); $b=[Convert]::ToBase64String($raw); $q=[char]39; $remote='sudo -n /bin/bash -c '+$q+'set -eo pipefail; data='+$b+'; echo $data | base64 -d | /bin/bash -n; source <(echo $data | base64 -d)'+$q; $flags=@('-F','NUL','-tt','-o','ConnectTimeout=8','-o','UserKnownHostsFile=./known_hosts','-o','GlobalKnownHostsFile=NUL','-o','StrictHostKeyChecking=yes','-o','HostKeyAlgorithms=ssh-ed25519','-o','UpdateHostKeys=no','-o','ClearAllForwardings=yes','-o','ForwardAgent=no','-o','IdentityAgent=none','-o','PreferredAuthentications=password','-o','NumberOfPasswordPrompts=2'); $ssh=Join-Path $env:SystemRoot 'System32\OpenSSH\ssh.exe'; if ($env:UFI_CHECK -eq 'yes'){if ($remote.Length -gt 29500 -or $raw -contains 13 -or $raw -contains 0){throw 'Invalid script'}; & $ssh -G @flags user@192.168.5.1 $remote | Select-String '^(hostname|user|stricthostkeychecking|userknownhostsfile|requesttty) '; exit $LASTEXITCODE}; & $ssh @flags user@192.168.5.1 $remote; exit $LASTEXITCODE"
set "rc=%errorlevel%"
if not "%rc%"=="0" echo Setup did not finish. Check USB, address 192.168.5.1 and SSH. Use option 3 to restore the hotspot.
popd
if /i not "%UFI_CHECK%"=="yes" pause
exit /b %rc%
