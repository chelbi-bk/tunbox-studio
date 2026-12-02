@echo off
setlocal
cd /d "%~dp0\.."

set "REPORT=tunbox-diag-report.txt"
(
  echo ====================================================================
  echo   TUNBOX STUDIO - DIAGNOSTIC EXTERNE HORS INTERFACE
  echo ====================================================================
  echo Date       : %DATE% %TIME%
  echo Dossier    : %CD%
  echo Utilisateur: %USERNAME%
  echo.
  echo --- 1. VERIFICATION FICHIERS ---
  if exist go.mod (echo [OK] go.mod present) else (echo [ERR] go.mod manquant)
  if exist dist\tunbox.exe (
    for %%I in ("dist\tunbox.exe") do echo [OK] dist\tunbox.exe ^(%%~zI octets, modifie %%~tI^)
  ) else (
    echo [WARN] dist\tunbox.exe absent
  )
  echo.
  echo --- 2. PROCESSUS ACTIFS ---
  tasklist /FI "IMAGENAME eq tunbox.exe" 2>nul
  tasklist /FI "IMAGENAME eq powershell.exe" 2>nul
  tasklist /FI "IMAGENAME eq qemu-system-x86_64.exe" 2>nul
  tasklist /FI "IMAGENAME eq vmconnect.exe" 2>nul
  echo.
  echo --- 3. PORTS LOCAUX (127.0.0.1) ---
  netstat -ano -p TCP | findstr "127.0.0.1"
  echo.
  echo --- 4. DIAGNOSTIC CLI (--no-elevate) ---
  if exist dist\tunbox.exe (
    dist\tunbox.exe version --no-elevate 2>&1
    dist\tunbox.exe thabbet --no-elevate 2>&1
  )
  echo.
  echo --- 5. CRASH LOGS EVENTUELS ---
  if exist tunbox-crash.log (
    echo [CRASH LOG Dossier Courant]
    type tunbox-crash.log
  ) else (
    echo Aucun tunbox-crash.log dans le dossier courant.
  )
  if exist TunBox-Data\tunbox-crash.log (
    echo [CRASH LOG TunBox-Data]
    type TunBox-Data\tunbox-crash.log
  )
  echo.
  echo --- 6. DERNIERES LIGNES DES LOGS VMs ---
  for /r "TunBox-Data" %%L in (*.log) do (
    echo --- Fichier : %%L ---
    powershell -NoProfile -Command "Get-Content -LiteralPath '%%L' -Tail 25" 2>nul
  )
) > "%REPORT%" 2>&1

echo ====================================================================
echo Rapport externe genere : %CD%\%REPORT%
echo ====================================================================
notepad "%REPORT%"
exit /b 0
