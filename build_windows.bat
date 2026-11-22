@echo off
setlocal
cd /d "%~dp0\.."

echo ==============================================================
echo   Compilation TunBox Studio v3.0 [EDITION 2130 - Tri-Moteur]
echo ==============================================================

where go >nul 2>nul
if %errorlevel% neq 0 (
    echo [GHALTA] Go mouch installe 3al PC hedha.
    pause
    exit /b 1
)

if not exist dist mkdir dist
set GOOS=windows
set GOARCH=amd64
go build -trimpath -ldflags="-s -w" -o dist\tunbox.exe .\cmd\tunbox

if %errorlevel% neq 0 (
    echo [GHALTA] Famma mochkel fil compilation.
    pause
    exit /b 1
)

echo.
echo [MREIGUEL] dist\tunbox.exe (v3.0 - Edition 2130) 7adher ya ghali !
echo - Pour Hyper-V Natif (0%% QEMU) : lance scripts\lancer_tunbox_admin.bat
echo - Ou double-clique directement sur dist\tunbox.exe
echo.
pause
