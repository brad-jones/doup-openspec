# Installs doup from a GitHub release: irm <url>/install.ps1 | iex
#
# DOUP_VERSION         the release to install, eg: 0.1.4 or v0.1.4. Default: the latest.
# DOUP_INSTALL_DIR     where to put doup. Default: %LOCALAPPDATA%\Programs\doup.
# DOUP_NO_MODIFY_PATH  when set, the user's PATH is left alone.
# DOUP_DOWNLOAD_URL    where releases are downloaded from, only changed by tests.
#
# See openspec/specs/release/install & docs/decisions/0045-*.md.

& {
  $ErrorActionPreference = 'Stop'
  # Windows PowerShell 5.1 is slow with a progress bar & defaults to old TLS versions.
  $ProgressPreference = 'SilentlyContinue'
  try { [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12 } catch { }

  function Fail($message) {
    throw "install.ps1: $message"
  }

  $repo = 'brad-jones/doup-openspec'

  # The architecture of the machine, not of this PowerShell process.
  $cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
  switch ($cpu) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { Fail "unsupported CPU $cpu, doup supports amd64 & arm64" }
  }
  if ($PSVersionTable.PSVersion.Major -ge 6 -and -not $IsWindows) {
    Fail 'unsupported operating system, use install.sh on linux & darwin'
  }

  $base = if ($env:DOUP_DOWNLOAD_URL) { $env:DOUP_DOWNLOAD_URL.TrimEnd('/') } else { "https://github.com/$repo/releases" }
  if ($env:DOUP_VERSION) {
    $url = "$base/download/v$($env:DOUP_VERSION.TrimStart('v'))"
  } else {
    $url = "$base/latest/download"
  }

  $installDir = if ($env:DOUP_INSTALL_DIR) { $env:DOUP_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\doup' }
  $installDir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($installDir)
  $archive = "doup-windows-$arch.zip"
  $staged = Join-Path $installDir 'doup.exe.new'
  $tmp = Join-Path ([IO.Path]::GetTempPath()) "doup-install-$([guid]::NewGuid().ToString('N'))"
  New-Item -ItemType Directory -Path $tmp | Out-Null

  try {
    Write-Host "Downloading doup for windows/$arch"
    try {
      Invoke-WebRequest -UseBasicParsing -Uri "$url/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt')
    } catch {
      $release = if ($env:DOUP_VERSION) { $env:DOUP_VERSION } else { 'latest' }
      Fail "release not found: $release"
    }
    try {
      Invoke-WebRequest -UseBasicParsing -Uri "$url/$archive" -OutFile (Join-Path $tmp $archive)
    } catch {
      Fail "downloading $url/$archive failed"
    }

    # Verify the checksum, then the provenance when gh can.
    $entry = Get-Content (Join-Path $tmp 'checksums.txt') |
      Where-Object { ($_ -split '\s+')[1] -eq $archive } | Select-Object -First 1
    if (-not $entry) { Fail "checksums.txt has no entry for $archive" }
    $expected = ($entry -split '\s+')[0]
    $actual = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $archive)).Hash
    if ($expected -ne $actual) { Fail "checksum mismatch for ${archive}: expected $expected, got $actual" }
    Write-Host 'Checksum verified'

    # Native commands writing to stderr would stop the script, so gh runs with errors relaxed & its exit codes checked.
    $verified = $false
    if (Get-Command gh -ErrorAction SilentlyContinue) {
      $ErrorActionPreference = 'Continue'
      & gh auth status *> $null
      $loggedIn = $LASTEXITCODE -eq 0
      if ($loggedIn) {
        & gh attestation verify (Join-Path $tmp $archive) --repo $repo *> $null
        $attested = $LASTEXITCODE -eq 0
      }
      $ErrorActionPreference = 'Stop'
      if ($loggedIn -and -not $attested) { Fail "the build provenance of $archive could not be verified" }
      $verified = $loggedIn
    }
    if ($verified) {
      Write-Host 'Build provenance verified'
    } else {
      Write-Host 'Build provenance was not verified, only the checksum was (it needs the GitHub CLI, logged in)'
    }

    Expand-Archive -Path (Join-Path $tmp $archive) -DestinationPath (Join-Path $tmp 'out')
    New-Item -ItemType Directory -Force -Path $installDir | Out-Null
    $target = Join-Path $installDir 'doup.exe'
    $old = "$target.old"

    # Stage the whole replacement first. A running doup.exe can be renamed but not overwritten, so the old one is moved
    # aside, & put back if the new one can't be moved into place, & removed once it isn't in use.
    Remove-Item -Force -ErrorAction SilentlyContinue $old, $staged
    Copy-Item -Force (Join-Path $tmp 'out\doup.exe') $staged
    if (Test-Path $target) { Move-Item -Force $target $old }
    try {
      Move-Item -Force $staged $target
    } catch {
      if (Test-Path $old) { Move-Item -Force $old $target }
      Remove-Item -Force -ErrorAction SilentlyContinue $staged
      throw
    }
    Remove-Item -Force -ErrorAction SilentlyContinue $old

    $version = & $target --version 2>$null
    if (-not $version) { $version = 'doup' }

    if (-not $env:DOUP_NO_MODIFY_PATH) {
      $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
      $entries = if ($userPath) { $userPath -split ';' | Where-Object { $_ } } else { @() }
      $full = [IO.Path]::GetFullPath($installDir).TrimEnd('\')
      $present = $entries | Where-Object { $_.TrimEnd('\') -ieq $full }
      if (-not $present) {
        [Environment]::SetEnvironmentVariable('Path', (@($entries) + $installDir) -join ';', 'User')
        Write-Host "Added $installDir to your PATH. Open a new terminal to use doup."
      }
    }

    Write-Host "Installed $version to $target"
  } finally {
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $tmp, $staged
  }
}
