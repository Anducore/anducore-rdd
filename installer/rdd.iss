; RDD installer — per-user, no admin required.
; Build:  ISCC.exe installer/rdd.iss   (expects binaries in bin\)
#define AppVer GetEnv("RDD_VERSION") != "" ? GetEnv("RDD_VERSION") : "0.1.0"

[Setup]
AppId={{7E2B3E0C-9A1F-4C4D-9E5D-4F1A2B3C4D5E}
AppName=Remote Data Drive
AppVersion={#AppVer}
AppPublisher=Anducore
AppPublisherURL=https://github.com/Anducore/anducore-rdd
DefaultDirName={localappdata}\Programs\Anducore\RDD
DefaultGroupName=Remote Data Drive
PrivilegesRequired=lowest
OutputDir=..\dist
OutputBaseFilename=rdd-setup-{#AppVer}
Compression=lzma2
SolidCompression=yes
ChangesEnvironment=yes
WizardStyle=modern

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "brazilianportuguese"; MessagesFile: "compiler:Languages\BrazilianPortuguese.isl"

[Tasks]
Name: "startup"; Description: "Start RDD tray at Windows logon"; GroupDescription: "Startup:"

[Files]
Source: "..\bin\rdd-daemon.exe"; DestDir: "{app}"
Source: "..\bin\rdd.exe"; DestDir: "{app}"
Source: "..\bin\rdd-tray.exe"; DestDir: "{app}"
Source: "..\README.md"; DestDir: "{app}"; Flags: isreadme

[Registry]
; user PATH += {app}
Root: HKCU; Subkey: "Environment"; ValueType: expandsz; ValueName: "Path"; ValueData: "{olddata};{app}"; Check: NeedsAddPath(ExpandConstant('{app}'))
; tray autostart (per-user daemon is spawned on demand by CLI/tray)
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "AnducoreRDD"; ValueData: """{app}\rdd-tray.exe"""; Tasks: startup

[Run]
Filename: "{app}\rdd-tray.exe"; Description: "Launch RDD tray"; Flags: nowait postinstall skipifsilent

[Code]
function NeedsAddPath(Dir: string): Boolean;
var
  OrigPath: string;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', OrigPath) then
    OrigPath := '';
  Result := Pos(';' + Uppercase(Dir) + ';', ';' + Uppercase(OrigPath) + ';') = 0;
end;

function InitializeSetup(): Boolean;
begin
  Result := True;
  // WinFsp is required for mounts; warn (not block) if missing.
  if not FileExists(ExpandConstant('{commonpf32}\WinFsp\bin\winfsp-x64.dll')) and
     not FileExists(ExpandConstant('{commonpf64}\WinFsp\bin\winfsp-x64.dll')) then
  begin
    if MsgBox('WinFsp was not detected. RDD needs it to mount drives.' + #13#10 +
              'Install it with:  winget install WinFsp.WinFsp' + #13#10#13#10 +
              'Continue anyway?', mbConfirmation, MB_YESNO) = IDNO then
      Result := False;
  end;
end;
