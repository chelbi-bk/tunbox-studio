; Script Inno Setup pour générer TunBox-Setup-v1.0.0.exe
#define MyAppName "TunBox Studio"
#define MyAppVersion "1.0.0"
#define MyAppPublisher "TunBox"
#define MyAppExeName "tunbox.exe"

[Setup]
AppId={{7B2E6B51-9F40-4A31-A7A2-8C2F4E1C1001}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
DefaultDirName={autopf}\TunBox
DefaultGroupName={#MyAppName}
OutputDir=..\dist
OutputBaseFilename=TunBox-Setup-v{#MyAppVersion}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible

[Languages]
Name: "french"; MessagesFile: "compiler:Languages\French.isl"

[Tasks]
Name: "desktopicon"; Description: "Créer une icône sur le Bureau"; GroupDescription: "Icônes supplémentaires :"

[Files]
Source: "..\dist\tunbox.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\README.md"; DestDir: "{app}"; Flags: ignoreversion
; Pour un installateur tout-en-un, copiez QEMU dans dist\qemu et décommentez :
; Source: "..\dist\qemu\*"; DestDir: "{app}\qemu"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#MyAppExeName}"; Description: "Lancer {#MyAppName}"; Flags: nowait postinstall skipifsilent
