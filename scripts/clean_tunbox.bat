@echo off
setlocal
cd /d "%~dp0\.."

echo ====================================================================
echo   NETTOYAGE TUNBOX STUDIO (PROCESSUS + BUILD + CACHE WEBVIEW2)
echo ====================================================================
echo Dossier cible : %CD%
echo.

echo [1/4] Arret des processus TunBox / workers PowerShell / consoles...
taskkill /F /IM tunbox.exe /T >nul 2>nul
taskkill /F /IM qemu-system-x86_64.exe /T >nul 2>nul
taskkill /F /IM vmconnect.exe /T >nul 2>nul
powershell -NoProfile -Command "Get-CimInstance Win32_Process -Filter \"Name = 'powershell.exe' AND CommandLine LIKE '%%-EncodedCommand%%'\" | Invoke-CimMethod -MethodName Terminate" >nul 2>nul
echo [OK] Processus nettoyes.

echo.
echo [2/4] Suppression du dossier de build (dist)...
if exist "dist" (
    rmdir /s /q "dist"
    echo [OK] Dossier dist supprime.
) else (
    echo [INFO] Dossier dist deja absent.
)

echo.
echo [3/4] Suppression des caches WebView2 (ui-runtime et ui-apphost)...
powershell -NoProfile -Command "Get-ChildItem -Path '.' -Include 'ui-runtime','ui-apphost' -Recurse -Directory -ErrorAction SilentlyContinue | Remove-Item -Recurse -Force -ErrorAction SilentlyContinue"
echo [OK] Caches WebView2 nettoyes (VMs et fichiers .txt/.ots preserves).

echo.
echo [4/4] Verification...
if exist "dist" (
    echo [WARN] dist existe encore (fichier verrouille ?).
) else (
    echo [MRIGUEL] Tout est propre ! Tu peux relancer scripts\build_windows.bat.
)
echo.
pause
exit /b 0
