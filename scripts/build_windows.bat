@echo off
setlocal
cd /d "%~dp0\.."

echo ==================================================
echo    Compilation de TunBox Studio (tunbox.exe)
echo ==================================================

where go >nul 2>nul
if %errorlevel% neq 0 (
    echo [GHALTA] Go mouch installe 3al PC hedha.
    echo Telechargi Go men https://go.dev/dl/ w 3awed jarreb.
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
echo [MREIGUEL] dist\tunbox.exe 7adher ya ghali !
echo - Double-clique 3la dist\tunbox.exe bech t7el l'interface TunBox Studio.
echo - Walla asta3mlou fil terminal : dist\tunbox.exe thabet
echo.
pause
