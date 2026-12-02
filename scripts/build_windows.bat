@echo off
setlocal
cd /d "%~dp0\.."

echo ====================================================================
echo   Compilation TunBox Studio 5.0 Kerkennah [APP DESKTOP NATIVE - PORTABLE]
echo ====================================================================
echo Dossier projet : %CD%
echo.

where go >nul 2>nul
if errorlevel 1 goto :no_go

if not exist go.mod goto :no_gomod
if not exist dist mkdir dist

set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0

echo [1/3] Telechargement du module Win32 WebView2 pur Go...
go get github.com/jchv/go-webview2@latest
if errorlevel 1 goto :fail_get
go mod tidy
if errorlevel 1 goto :fail_tidy

echo.
echo [2/3] Integration Icone 2130 + Manifest UAC Administrateur...
go run github.com/akavel/rsrc@latest -manifest assets\tunbox.manifest -ico assets\tunbox-2130.ico -arch amd64 -o cmd\tunbox\rsrc_windows_amd64.syso
if errorlevel 1 goto :rsrc_fallback
echo [OK] Icone 2130 + bouclier UAC integres dans tunbox.exe !
goto :do_build

:rsrc_fallback
echo [INFO] rsrc ignore - auto-elevation UAC et icone actives au runtime.
if exist cmd\tunbox\rsrc_windows_amd64.syso del /f /q cmd\tunbox\rsrc_windows_amd64.syso

:do_build
echo.
echo [3/3] Compilation de l'application Desktop autonome...
go build -trimpath -ldflags="-H=windowsgui -s -w" -o dist\tunbox.exe .\cmd\tunbox
if errorlevel 1 goto :fail_build

if not exist dist\tunbox.exe goto :fail_missing

echo.
echo ====================================================================
echo [MRIGUEL] Compilation reussie !
for %%I in ("dist\tunbox.exe") do echo Fichier : %%~fI ^(%%~zI octets^)
echo.
echo Double-clique directement sur dist\tunbox.exe :
echo   - Demande automatiquement les droits Administrateur UAC
echo   - Ouvre une vraie fenetre Desktop Win32 sans navigateur web ni CMD
echo   - 100%% portable : cree TunBox-Data a cote de tunbox.exe
echo ====================================================================
echo.
pause
exit /b 0

:no_go
echo [GHALTA] Go n'est pas installe ou introuvable dans le PATH.
pause
exit /b 1

:no_gomod
echo [GHALTA] go.mod introuvable dans %CD%.
echo Verifie que tu as bien decompresse tout le ZIP avant de lancer ce script.
pause
exit /b 1

:fail_get
echo [GHALTA] Impossible de telecharger github.com/jchv/go-webview2.
echo Verifie ta connexion internet puis relance ce script.
pause
exit /b 1

:fail_tidy
echo [GHALTA] Erreur lors de go mod tidy.
pause
exit /b 1

:fail_build
echo [GHALTA] Erreur lors de go build. Regarde le message d'erreur ci-dessus.
pause
exit /b 1

:fail_missing
echo [GHALTA] go build s'est termine mais dist\tunbox.exe est introuvable.
echo Verifie si un antivirus a bloque la creation de dist\tunbox.exe.
pause
exit /b 1
