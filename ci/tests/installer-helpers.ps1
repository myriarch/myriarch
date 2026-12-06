# Copyright The Myriarch Authors
# SPDX-License-Identifier: Apache-2.0

# Tests of helper functions of deploy/scripts/install-windows.ps1 (dot-sourced; the script does not run its main code
# then): the identity patterns bound to the version, the verifier order and the cosign version floor, the re-hash after a
# copy and the fail-closed registry ACL of the service key. Windows-only APIs are replaced by functions, so the test also runs with PowerShell on
# Linux and macOS. Called by ci/tests/installer-verify.ps1 in a child process (the dot-sourced script defines variables).
param([Parameter(Mandatory)][string]$Installer)
Set-StrictMode -Version 2.0
$ErrorActionPreference = 'Stop'
. $Installer
$ErrorActionPreference = 'Stop'

$script:failures = 0
function Check { param([string]$Title, [bool]$Ok) if ($Ok) { Write-Host "  ok    $Title" } else { $script:failures++; Write-Host "  FAIL  $Title" } }
function Message-Of { param([scriptblock]$Block) try { & $Block; return '' } catch { return $_.Exception.Message } }

# ---- Identity pattern bound to the requested version ---------------------------------------------------
$id = Get-CertIdentity -Workflow 'base-release' -Version '0.161.0'
$base = 'https://github.com/open-telemetry/opentelemetry-collector-releases/.github/workflows/base-release.yaml@refs/tags/'
Check 'the identity matches the tag of the requested version' ([regex]::IsMatch($base + 'v0.161.0', $id))
Check 'the identity does not match another tag' (-not [regex]::IsMatch($base + 'v0.160.0', $id))
Check 'the identity is not a prefix pattern (v0.1610, v10.161.0)' (-not [regex]::IsMatch($base + 'v0.1610', $id) -and -not [regex]::IsMatch($base + 'v10.161.0', $id))
Check 'the identity ends with the escaped tag and an end anchor' ($id.EndsWith('@refs/tags/v0\.161\.0$'))
$sid = Get-CertIdentity -Workflow 'base-binary-release' -Version '0.160.0'
Check 'the supervisor identity uses the binary release workflow' ($sid.Contains('/base-binary-release\.yaml@refs/tags/v0\.160\.0$'))

# ---- Release identity (checksums.txt of a Myriarch release) bound to the updater version -----------------------
$rid = Get-ReleaseCertIdentity -Version '0.1.0-rc.1'
$rbase = 'https://github.com/myriarch/myriarch/.github/workflows/'
Check 'the release identity is exact: release.yml of myriarch/myriarch at the tag, dots escaped, anchored' ($rid -ceq '^https://github\.com/myriarch/myriarch/\.github/workflows/release\.yml@refs/tags/v0\.1\.0-rc\.1$')
Check 'the release identity matches the tag of the version' ([regex]::IsMatch($rbase + 'release.yml@refs/tags/v0.1.0-rc.1', $rid))
Check 'the release identity does not match another tag, a longer tag or a dot replaced by another character' (
  -not [regex]::IsMatch($rbase + 'release.yml@refs/tags/v0.1.0-rc.10', $rid) -and -not [regex]::IsMatch($rbase + 'release.yml@refs/tags/v0.1.0', $rid) -and
  -not [regex]::IsMatch($rbase + 'release.yml@refs/tags/v0x1x0-rc.1', $rid))
Check 'the release identity does not match another workflow, repository, fork or branch' (
  -not [regex]::IsMatch($rbase + 'ci.yml@refs/tags/v0.1.0-rc.1', $rid) -and
  -not [regex]::IsMatch('https://github.com/evil/myriarch/.github/workflows/release.yml@refs/tags/v0.1.0-rc.1', $rid) -and
  -not [regex]::IsMatch('https://github.com/myriarch/myriarch-fork/.github/workflows/release.yml@refs/tags/v0.1.0-rc.1', $rid) -and
  -not [regex]::IsMatch($rbase + 'release.yml@refs/heads/main', $rid))

# ---- Verifier order and the cosign version floor -----------------------------------------------------------
$tmp = Join-Path ([IO.Path]::GetTempPath()) ('myriarch-helpers-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tmp | Out-Null
function New-CosignStub { param([string]$Dir, [string]$VersionLine)
  New-Item -ItemType Directory -Path $Dir -Force | Out-Null
  Set-Content -LiteralPath (Join-Path $Dir 'cosign.exe') -Value "#!/bin/sh`nif [ `"`$1`" = version ]; then echo '$VersionLine'; fi`nexit 0`n" -NoNewline
  & chmod 755 (Join-Path $Dir 'cosign.exe')
}
$origPath = $env:PATH
$L = @{ Updater = Join-Path $tmp 'no-installed-updater' }
$downloaded = Join-Path $tmp 'myriarch-updater.exe'
$fresh = { $script:VerifierPath = ''; $script:UpdaterDownload = ''; $script:Verifier = ''; $script:UpdaterSha256 = ''; $script:UpdaterChecksumsUrl = ''; $script:VerifySignatures = 'require' }

# cosign.exe in a directory that unprivileged accounts can write is never used (here: every directory on POSIX)
New-CosignStub -Dir (Join-Path $tmp 'cosign-ok') -VersionLine 'GitVersion:    v3.1.3'
$env:PATH = (Join-Path $tmp 'cosign-ok') + [IO.Path]::PathSeparator + $origPath
& $fresh
$msg = Message-Of { Resolve-Verifier -L $L }
Check 'cosign.exe from a directory that unprivileged accounts can write is not used' ($msg -match '\[sigstore_verifier_missing\]' -and $script:VerifierPath -eq '')

# the SHA-256 checked updater counts only with -UpdaterSha256 and without -UpdaterChecksumsUrl
& $fresh; $script:UpdaterDownload = $downloaded; $script:UpdaterSha256 = ('a' * 64)
Resolve-Verifier -L $L
Check 'the hash-checked updater is the verifier with -UpdaterSha256 (although cosign.exe is in a user-writable PATH directory)' ($script:VerifierPath -eq $downloaded)
& $fresh; $script:UpdaterDownload = $downloaded; $script:UpdaterSha256 = ('a' * 64); $script:UpdaterChecksumsUrl = 'https://example.com/checksums.txt'
$msg = Message-Of { Resolve-Verifier -L $L }
Check 'with -UpdaterChecksumsUrl the downloaded updater is never the verifier' ($msg -match '\[sigstore_verifier_missing\]' -and $script:VerifierPath -eq '')
& $fresh; $script:UpdaterDownload = $downloaded
$msg = Message-Of { Resolve-Verifier -L $L }
Check 'an updater without a trusted hash is never the verifier' ($msg -match '\[sigstore_verifier_missing\]' -and $script:VerifierPath -eq '')

# an installed updater comes before cosign.exe
$L2 = @{ Updater = Join-Path $tmp 'installed-updater' }
New-Item -ItemType Directory -Path $L2.Updater | Out-Null
Set-Content -LiteralPath (Join-Path $L2.Updater 'myriarch-updater.exe') -Value 'x' -NoNewline
& $fresh; $script:UpdaterChecksumsUrl = 'https://example.com/checksums.txt'
Resolve-Verifier -L $L2
Check 'an already installed myriarch-updater is the verifier of a new checksums.txt' ($script:VerifierPath -eq (Join-Path $L2.Updater 'myriarch-updater.exe'))

# -Verifier: a cosign must be 3.0.4 or newer
foreach ($case in @(@('v3.0.3', $false), @('v3.0.4', $true), @('v3.1.3', $true), @('v4.0.0', $true), @('v2.4.1', $false))) {
  $dir = Join-Path $tmp ('v-' + $case[0]); New-CosignStub -Dir $dir -VersionLine ('GitVersion:    ' + $case[0])
  & $fresh; $script:Verifier = Join-Path $dir 'cosign.exe'
  $msg = Message-Of { Resolve-Verifier -L $L }
  if ($case[1]) { Check "-Verifier cosign $($case[0]) is accepted" ($msg -eq '' -and $script:VerifierPath -eq $script:Verifier) }
  else { Check "-Verifier cosign $($case[0]) is refused with sigstore_verifier_outdated" ($msg -match '\[sigstore_verifier_outdated\]' -and $script:VerifierPath -eq '') }
}
$dir = Join-Path $tmp 'v-devel'; New-CosignStub -Dir $dir -VersionLine 'GitVersion:    devel'
& $fresh; $script:Verifier = Join-Path $dir 'cosign.exe'
$msg = Message-Of { Resolve-Verifier -L $L }
Check '-Verifier cosign without a usable version is refused' ($msg -match '\[sigstore_verifier_outdated\]')
& $fresh; $script:Verifier = Join-Path $dir 'cosign.exe'; $script:VerifySignatures = 'skip'
Check 'with -VerifySignatures skip no verifier is needed' ((Message-Of { Resolve-Verifier -L $L }) -eq '')

# cosign.exe from an administrator-only directory (Test-AdminOnlyDirectory replaced for the test): version floor and fallback
function Test-AdminOnlyDirectory { param([string]$Path) return $true }
New-CosignStub -Dir (Join-Path $tmp 'admin-old') -VersionLine 'GitVersion:    v3.0.3'
$env:PATH = (Join-Path $tmp 'admin-old') + [IO.Path]::PathSeparator + $origPath
& $fresh
$msg = Message-Of { Resolve-Verifier -L $L }
Check 'cosign.exe 3.0.3 from an administrator-only directory is refused with sigstore_verifier_outdated' ($msg -match '\[sigstore_verifier_outdated\]' -and $script:VerifierPath -eq '')
$env:PATH = (Join-Path $tmp 'cosign-ok') + [IO.Path]::PathSeparator + $origPath
& $fresh
Resolve-Verifier -L $L
Check 'cosign.exe 3.1.3 from an administrator-only directory is accepted' ($script:VerifierPath -eq (Join-Path (Join-Path $tmp 'cosign-ok') 'cosign.exe'))
$env:PATH = (Join-Path $tmp 'admin-old') + [IO.Path]::PathSeparator + $origPath
& $fresh
Resolve-Verifier -L $L2
Check 'an old cosign.exe does not hide an installed myriarch-updater' ($script:VerifierPath -eq (Join-Path $L2.Updater 'myriarch-updater.exe'))
$env:PATH = $origPath

# a pre-release of the minimum is older than the minimum
foreach ($case in @(@('v3.0.4-rc.1', $false), @('v3.0.5-rc.1', $true), @('v3.0.4+build', $true))) {
  $dir = Join-Path $tmp ('pre-' + $case[0]); New-CosignStub -Dir $dir -VersionLine ('GitVersion:    ' + $case[0])
  & $fresh; $script:Verifier = Join-Path $dir 'cosign.exe'
  $msg = Message-Of { Resolve-Verifier -L $L }
  if ($case[1]) { Check "-Verifier cosign $($case[0]) is accepted" ($msg -eq '' -and $script:VerifierPath -eq $script:Verifier) }
  else { Check "-Verifier cosign $($case[0]) is refused with sigstore_verifier_outdated" ($msg -match '\[sigstore_verifier_outdated\]' -and $script:VerifierPath -eq '') }
}

# -Verifier in a directory that unprivileged accounts can change is refused before it is run (the ACL check is replaced here)
function Test-AclEnforced { return $true }
function Test-AdminOnlyDirectory { param([string]$Path) return -not ($Path -like '*unsafe*') }
$dir = Join-Path $tmp 'unsafe-tools'; New-CosignStub -Dir $dir -VersionLine 'GitVersion:    v3.1.3'
& $fresh; $script:Verifier = Join-Path $dir 'cosign.exe'
$msg = Message-Of { Resolve-Verifier -L $L }
Check '-Verifier in a user-writable directory is refused with directory_unsafe' ($msg -match '\[directory_unsafe\]' -and $script:VerifierPath -eq '')
$dir = Join-Path $tmp 'unsafe-updater'; New-Item -ItemType Directory -Path $dir -Force | Out-Null
Set-Content -LiteralPath (Join-Path $dir 'myriarch-updater.exe') -Value 'x' -NoNewline
& $fresh; $script:Verifier = Join-Path $dir 'myriarch-updater.exe'
$msg = Message-Of { Resolve-Verifier -L $L }
Check 'an updater passed as -Verifier from a user-writable directory is refused too' ($msg -match '\[directory_unsafe\]' -and $script:VerifierPath -eq '')
$dir = Join-Path $tmp 'safe-tools'; New-CosignStub -Dir $dir -VersionLine 'GitVersion:    v3.1.3'
& $fresh; $script:Verifier = Join-Path $dir 'cosign.exe'
$msg = Message-Of { Resolve-Verifier -L $L }
Check '-Verifier in an administrator-only directory is accepted' ($msg -eq '' -and $script:VerifierPath -eq $script:Verifier)
& $fresh; $script:Verifier = Join-Path (Join-Path $tmp 'unsafe-tools') 'cosign.exe'; $script:VerifySignatures = 'skip'
Check 'with -VerifySignatures skip no verifier is run, so its location does not matter' ((Message-Of { Resolve-Verifier -L $L }) -eq '')
function Test-AclEnforced { return $false }
function Test-AdminOnlyDirectory { param([string]$Path) return $true }

# tar from the PATH (no tar.exe in the system directory, as on POSIX): only from an administrator-only directory
function Test-AclEnforced { return $true }
function Test-AdminOnlyDirectory { param([string]$Path) return -not ($Path -like '*unsafe*') }
foreach ($d in @('unsafe-tar', 'safe-tar')) {
  New-Item -ItemType Directory -Path (Join-Path $tmp $d) -Force | Out-Null
  Set-Content -LiteralPath (Join-Path (Join-Path $tmp $d) 'tar.exe') -Value "#!/bin/sh`nexit 0`n" -NoNewline
  & chmod 755 (Join-Path (Join-Path $tmp $d) 'tar.exe')
}
$env:PATH = (Join-Path $tmp 'unsafe-tar') + [IO.Path]::PathSeparator + $origPath
$msg = Message-Of { Resolve-TarPath }
Check 'tar from a directory that unprivileged accounts can write is refused with tool_missing' ($msg -match '\[tool_missing\].*unsafe-tar')
$env:PATH = (Join-Path $tmp 'safe-tar') + [IO.Path]::PathSeparator + $origPath
Check 'tar from an administrator-only directory is used' ((Resolve-TarPath) -eq (Join-Path (Join-Path $tmp 'safe-tar') 'tar.exe'))
$env:PATH = (Join-Path $tmp 'unsafe-tar') + [IO.Path]::PathSeparator + $origPath
function Test-AclEnforced { return $false }
Check 'without ACL enforcement (not Windows) the tar of the PATH is used' ((Resolve-TarPath) -eq (Join-Path (Join-Path $tmp 'unsafe-tar') 'tar.exe'))
$env:PATH = $origPath
function Test-AdminOnlyDirectory { param([string]$Path) return $true }

# ---- Copy with re-hash ---------------------------------------------------------------------------------------
$src = Join-Path $tmp 'src.bin'
Set-Content -LiteralPath $src -Value 'payload' -NoNewline
$good = Get-Sha256 -Path $src
$dst = Join-Path $tmp 'dst.bin'
Copy-VerifiedFile -Source $src -Destination $dst -ExpectedHash $good
Check 'a file with the verified hash is copied' (Test-Path -LiteralPath $dst)
Remove-Item -LiteralPath $dst
$msg = Message-Of { Copy-VerifiedFile -Source $src -Destination $dst -ExpectedHash ('0' * 64) }
Check 'a file that changed after the check stops the installation with checksum_mismatch' ($msg -match '\[checksum_mismatch\]')
Check '... and the copy is removed' (-not (Test-Path -LiteralPath $dst))

# ---- Registry ACL of the service key -----------------------------------------------------------------------------
$script:wrote = $false
$script:allowSids = @('S-1-5-18', 'S-1-5-32-544', 'S-1-5-32-545')   # SYSTEM, Administrators, BUILTIN\Users
function New-ProtectedRegistrySecurity { return 'acl' }
function Set-Acl { param($Path, $AclObject) }
function Get-RegistryAllowSids { param($Path) return $script:allowSids }
function Get-ItemProperty { param($Path, $Name, $ErrorAction) return $null }
function Set-ItemProperty { param($Path, $Name, $Value, $Type) $script:wrote = $true }
$msg = Message-Of { Set-SupervisorEnvironment -TokenValue 'myre_token' }
Check 'an explicit entry for BUILTIN\Users on the service key stops the installation with acl_failed' ($msg -match '\[acl_failed\]')
Check '... before the token is written' (-not $script:wrote)
$script:allowSids = @('S-1-5-18', 'S-1-5-32-544')
$msg = Message-Of { Set-SupervisorEnvironment -TokenValue 'myre_token' }
Check 'with SYSTEM and Administrators only the token is written' ($msg -eq '' -and $script:wrote)

# ---- Owners in the data tree (Assert-TreeAcl) ---------------------------------------------------------------------
# The running service creates files of its own (supervisor\agent.log): its SID may own entries below the directories that it can
# write, nowhere else, and nobody else may own anything.
$pd = Join-Path $tmp 'ProgramData'
foreach ($d in @('supervisor', 'storage', 'config', 'updater')) { New-Item -ItemType Directory -Path (Join-Path $pd $d) -Force | Out-Null }
$svc = 'S-1-5-80-1-2-3-4-5'
$script:owners = @{}
$script:lookupErrors = @{}   # path -> exception that the owner lookup throws
$script:removeOnLookup = $false   # the lookup first deletes the entry from disk, as the supervisor does between enumeration and inspection
function Get-OwnerSid { param([string]$Path) if ($script:lookupErrors.ContainsKey($Path)) { if ($script:removeOnLookup) { Remove-Item -LiteralPath $Path -Force -ErrorAction SilentlyContinue }; throw $script:lookupErrors[$Path] } if ($script:owners.ContainsKey($Path)) { return $script:owners[$Path] } return 'S-1-5-32-544' }
function Get-Acl { param($LiteralPath) $o = [pscustomobject]@{}; $o | Add-Member -MemberType ScriptMethod -Name GetAccessRules -Value { param($a, $b, $c) @() }; return $o }
$allowed = @('S-1-5-18', 'S-1-5-32-544', $svc)
$roots = @((Join-Path $pd 'supervisor'), (Join-Path $pd 'storage'))
$assertTree = { Assert-TreeAcl -Path $pd -AllowedSids $allowed -ServiceSid $svc -ServiceOwnedRoots $roots }
$agentLog = Join-Path (Join-Path $pd 'supervisor') 'agent.log'
$queued = Join-Path (Join-Path $pd 'storage') 'queue.db'
$token = Join-Path (Join-Path $pd 'config') 'enrollment-token'
foreach ($f in @($agentLog, $queued, $token)) { Set-Content -LiteralPath $f -Value 'x' -NoNewline }
Check 'a tree owned by SYSTEM and Administrators passes' ((Message-Of $assertTree) -eq '')
$script:owners[$agentLog] = $svc
$script:owners[$queued] = $svc
Check 'files that the service owns in its supervisor and storage directories pass (second run after the service created them)' ((Message-Of $assertTree) -eq '')
$script:owners[$token] = $svc
Check 'a file that the service owns under Config stops the installation with directory_unsafe' ((Message-Of $assertTree) -match '\[directory_unsafe\].*enrollment-token')
$script:owners.Remove($token)
$script:owners[(Join-Path $pd 'updater')] = $svc
Check 'a directory that the service owns outside its directories stops the installation with directory_unsafe' ((Message-Of $assertTree) -match '\[directory_unsafe\].*updater')
$script:owners.Remove((Join-Path $pd 'updater'))
$script:owners[$agentLog] = 'S-1-5-21-1-2-3-1001'
Check 'a file of a local user in the supervisor directory stops the installation with directory_unsafe' ((Message-Of $assertTree) -match '\[directory_unsafe\].*agent\.log')
$script:owners[$agentLog] = 'S-1-5-80-9-9-9-9-9'
Check 'a file of another service account in the supervisor directory stops the installation with directory_unsafe' ((Message-Of $assertTree) -match '\[directory_unsafe\].*agent\.log')
$script:owners[$agentLog] = $svc
Check 'without -ServiceSid the service is no trusted owner anywhere' ((Message-Of { Assert-TreeAcl -Path $pd -AllowedSids $allowed }) -match '\[directory_unsafe\]')
Check 'a path that only shares the prefix of a service directory, and the directory itself, are not below it' (-not (Test-PathUnder -Path "$($roots[0])-other\x" -Root $roots[0]) -and (Test-PathUnder -Path $agentLog -Root $roots[0]) -and (-not (Test-PathUnder -Path $roots[0] -Root $roots[0])))

$script:owners[$roots[0]] = $svc
Check 'the service as the owner of the supervisor directory itself stops the installation with directory_unsafe' ((Message-Of $assertTree) -match '\[directory_unsafe\].*supervisor')
$script:owners.Remove($roots[0])
$script:owners[$roots[1]] = $svc
Check 'the service as the owner of the storage directory itself stops the installation with directory_unsafe' ((Message-Of $assertTree) -match '\[directory_unsafe\].*storage')
$script:owners.Remove($roots[1])

# An entry that the running supervisor removes between the enumeration and the inspection is checked; every other error fails.
$vanished = Join-Path (Join-Path $pd 'supervisor') 'validate-config-1.yaml'
$notFound = [System.Management.Automation.ItemNotFoundException]::new("Cannot find path '$vanished' because it does not exist.")
$script:lookupErrors[$vanished] = $notFound
Set-Content -LiteralPath $vanished -Value 'x' -NoNewline
$script:removeOnLookup = $true
Check 'an entry that is removed between enumeration and inspection is treated as checked' ((Message-Of $assertTree) -eq '' -and -not (Test-Path -LiteralPath $vanished))
$script:removeOnLookup = $false
Set-Content -LiteralPath $vanished -Value 'x' -NoNewline
Check 'a not-found error for an entry that still exists stops the installation' ((Message-Of $assertTree) -match 'does not exist')
$script:lookupErrors[$vanished] = [System.UnauthorizedAccessException]::new('Access is denied')
$script:removeOnLookup = $true
Check 'another error on an entry stops the installation, also when the entry is gone afterwards' ((Message-Of $assertTree) -match 'Access is denied')
$script:removeOnLookup = $false
$script:lookupErrors.Clear()
Check 'the tree passes again without the failures' ((Message-Of $assertTree) -eq '')

# ---- Hard links in the data tree (Assert-NoHardLink, Protect-DirectoryTree) ----------------------------------------------
# A file with several hard links must stop the installation before the first permission change (SetAccessControl on the root
# propagates to the children, icacls resets them), because that would also change the other entries of that file. The link count,
# SetAccessControl, icacls and the owner lookup are replaced.
$hd = Join-Path $tmp 'HardLinkData'
foreach ($d in @('supervisor', 'storage', 'config')) { New-Item -ItemType Directory -Path (Join-Path $hd $d) -Force | Out-Null }
$hlFiles = @{}
foreach ($f in @('supervisor/agent.log', 'storage/queue.db', 'config/supervisor.yaml')) {
  $hlFiles[$f] = Join-Path $hd $f
  Set-Content -LiteralPath $hlFiles[$f] -Value 'x' -NoNewline
}
$script:SidSystem = 'S-1-5-18'; $script:SidAdmins = 'S-1-5-32-544'; $script:SidTrustedInstaller = 'S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464'
$script:linkCounts = @{}
$script:linkFails = @{}
$script:linkNulls = @{}
$script:icaclsCalls = 0
$script:setAclCalls = 0
function Get-FileLinkCount {
  param([string]$Path)
  if ($script:linkFails.ContainsKey($Path)) { throw 'access denied' }
  if ($script:linkNulls.ContainsKey($Path)) { return $null }
  if ($script:linkCounts.ContainsKey($Path)) { return $script:linkCounts[$Path] }
  return 1
}
function Invoke-Icacls { param([string[]]$Arguments) $script:icaclsCalls++ }
# The DACL objects of the real function exist on Windows only: stand-ins keep the rest of Protect-DirectoryTree real.
function New-Object {
  param([string]$TypeName, $ArgumentList)
  if ($TypeName -match '^System\.Security\.(AccessControl|Principal)\.|^System\.IO\.DirectoryInfo$') {
    $o = [pscustomobject]@{}
    foreach ($m in @('SetAccessRuleProtection', 'AddAccessRule')) { $o | Add-Member -MemberType ScriptMethod -Name $m -Value { param($a, $b) } }
    $o | Add-Member -MemberType ScriptMethod -Name 'SetAccessControl' -Value { param($a) $script:setAclCalls++ }
    return $o
  }
  Microsoft.PowerShell.Utility\New-Object @PSBoundParameters
}
foreach ($f in $hlFiles.Keys) {
  $script:linkCounts = @{ $hlFiles[$f] = 2 }
  $script:icaclsCalls = 0; $script:setAclCalls = 0
  $msg = Message-Of { Protect-DirectoryTree -Path $hd }
  Check "a file with 2 links under $($f.Split('/')[0]) stops the installation with directory_unsafe before any permission change" ($msg -match '\[directory_unsafe\].*2 hard links' -and $script:icaclsCalls -eq 0 -and $script:setAclCalls -eq 0)
}
$script:linkCounts = @{}
$script:linkFails = @{ $hlFiles['storage/queue.db'] = $true }
$script:icaclsCalls = 0; $script:setAclCalls = 0
$msg = Message-Of { Protect-DirectoryTree -Path $hd }
Check 'a link count that cannot be read (error) stops the installation with directory_unsafe before any permission change' ($msg -match '\[directory_unsafe\].*could not determine' -and $script:icaclsCalls -eq 0 -and $script:setAclCalls -eq 0)
$script:linkFails = @{}
$script:linkNulls = @{ $hlFiles['storage/queue.db'] = $true }
$script:icaclsCalls = 0; $script:setAclCalls = 0
$msg = Message-Of { Protect-DirectoryTree -Path $hd }
Check 'a link count of $null stops the installation with directory_unsafe before any permission change' ($msg -match '\[directory_unsafe\].*could not determine' -and $script:icaclsCalls -eq 0 -and $script:setAclCalls -eq 0)
$script:linkNulls = @{}
$script:linkCounts = @{ $hlFiles['storage/queue.db'] = 0 }
$script:icaclsCalls = 0; $script:setAclCalls = 0
$msg = Message-Of { Protect-DirectoryTree -Path $hd }
Check 'a link count of 0 stops the installation with directory_unsafe before any permission change' ($msg -match '\[directory_unsafe\]' -and $script:icaclsCalls -eq 0 -and $script:setAclCalls -eq 0)
# Directories are not files: even with a count of 2 they do not stop the installation.
$script:linkCounts = @{ $hd = 2 }
foreach ($d in @('supervisor', 'storage', 'config')) { $script:linkCounts[(Join-Path $hd $d)] = 2 }
$script:icaclsCalls = 0; $script:setAclCalls = 0
$msg = Message-Of { Protect-DirectoryTree -Path $hd }
Check 'directories with a count of 2 do not stop the installation; the reset runs' ($msg -eq '' -and $script:icaclsCalls -eq 2 -and $script:setAclCalls -eq 1)
$script:linkCounts = @{}
$script:icaclsCalls = 0; $script:setAclCalls = 0
$msg = Message-Of { Protect-DirectoryTree -Path $hd }
Check 'with one link on every file the reset runs' ($msg -eq '' -and $script:icaclsCalls -eq 2 -and $script:setAclCalls -eq 1)
if ([Environment]::OSVersion.Platform -eq [PlatformID]::Win32NT) {
  Remove-Item -Path Function:\Get-FileLinkCount
  . $Installer   # restores the real Get-FileLinkCount (Add-Type only once)
  $one = Join-Path $tmp 'one.txt'; $two = Join-Path $tmp 'two.txt'
  Set-Content -LiteralPath $one -Value 'x' -NoNewline
  Check 'on NTFS a file has one link' ((Get-FileLinkCount -Path $one) -eq 1)
  New-Item -ItemType HardLink -Path $two -Target $one | Out-Null
  Check 'on NTFS both entries of a hard-linked file have 2 links' ((Get-FileLinkCount -Path $one) -eq 2 -and (Get-FileLinkCount -Path $two) -eq 2)
}

Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
if ($script:failures -gt 0) { exit 1 }
