@echo off
setlocal
cd /d "%~dp0\.."

if not exist "dist\tunbox.exe" (
    echo [TANBIH] dist\tunbox.exe mouch mawjoud, compilation automatique...
    call scripts\build_windows.bat
)

echo [TunBox 2130] Demarrage en mode Administrateur pour activer le moteur natif Hyper-V...
powershell -NoProfile -Command "Start-Process -FilePath '%~dp0..\dist\tunbox.exe' -Verb RunAs"
