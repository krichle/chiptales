; Windows installer of chiptales, built with Inno Setup 6 by
; .github/workflows/release.yml (see .github/CONTRIBUTING.md):
;
;   iscc /DVersion=1.2.3 packaging\windows\chiptales.iss
;
; It expects dist\windows\chiptales-amd64.exe and chiptales-arm64.exe and
; writes dist\chiptales-windows-setup.exe. It installs for the
; current user only, so it needs no administrator rights. This file is UTF-8
; with a byte order mark, which Inno Setup needs for the author's name.

#ifndef Version
  #define Version "0.0.0-dev"
#endif
; The numeric part, for the file details of the installer.
#define NumVersion Copy(Version, 1, Pos("-", Version + "-") - 1)
#define Root "..\.."
#define TerminalFragments "{localappdata}\Microsoft\Windows Terminal\Fragments\chiptales"

[Setup]
AppId={{2076AFD8-E3E3-4628-B0E6-7854D12361F6}
AppName=chiptales
AppVersion={#Version}
AppVerName=chiptales {#Version}
AppPublisher=Šimon Kotršál
AppPublisherURL=https://github.com/krichle/chiptales
AppSupportURL=https://github.com/krichle/chiptales/issues
AppCopyright=Copyright (c) 2026 Šimon Kotršál
VersionInfoVersion={#NumVersion}
VersionInfoDescription=chiptales installer
VersionInfoProductName=chiptales
DefaultDirName={autopf}\chiptales
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
ChangesEnvironment=yes
LicenseFile={#Root}\LICENSE
SetupIconFile={#Root}\assets\brand\chiptales.ico
UninstallDisplayIcon={app}\chiptales.exe
UninstallDisplayName=chiptales
; In a folder of its own, so that the program folder holds only what a user
; opens.
UninstallFilesDir={app}\uninstall
OutputDir={#Root}\dist
OutputBaseFilename=chiptales-windows-setup
WizardStyle=modern
Compression=lzma2/max
SolidCompression=yes

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "path"; Description: "Add chiptales to PATH, so that it works in any terminal"
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#Root}\dist\windows\chiptales-amd64.exe"; DestDir: "{app}"; DestName: "chiptales.exe"; Check: not IsArm64; Flags: ignoreversion
Source: "{#Root}\dist\windows\chiptales-arm64.exe"; DestDir: "{app}"; DestName: "chiptales.exe"; Check: IsArm64; Flags: ignoreversion
Source: "{#Root}\LICENSE"; DestDir: "{app}"; DestName: "LICENSE.txt"
Source: "{#Root}\legal\LICENSE-docs"; DestDir: "{app}"; DestName: "LICENSE-docs.txt"
Source: "{#Root}\legal\TRADEMARKS.md"; DestDir: "{app}"; DestName: "TRADEMARKS.txt"
Source: "{#Root}\legal\THIRD_PARTY_NOTICES"; DestDir: "{app}"; DestName: "THIRD_PARTY_NOTICES.txt"
; Plain text: the README of the repository is Markdown written for GitHub.
Source: "README.txt"; DestDir: "{app}"
Source: "{#Root}\docs\chiptales-user-guide.pdf"; DestDir: "{app}"
; The icon of the Windows Terminal profile (see WriteTerminalProfile).
Source: "{#Root}\assets\brand\chiptales.ico"; DestDir: "{#TerminalFragments}"

; Left by 0.1.0-beta.1, which kept the uninstaller in the program folder and
; installed the Markdown files under their own names.
[InstallDelete]
Type: files; Name: "{app}\README.md"
Type: files; Name: "{app}\TRADEMARKS.md"
Type: files; Name: "{app}\unins000.exe"
Type: files; Name: "{app}\unins000.dat"

[Icons]
Name: "{autoprograms}\chiptales"; Filename: "{code:LaunchFile}"; Parameters: "{code:LaunchParameters}"; WorkingDir: "{%USERPROFILE}"; IconFilename: "{app}\chiptales.exe"; Comment: "Read-only chip card decoder"
Name: "{autoprograms}\chiptales user guide"; Filename: "{app}\chiptales-user-guide.pdf"
Name: "{autodesktop}\chiptales"; Filename: "{code:LaunchFile}"; Parameters: "{code:LaunchParameters}"; WorkingDir: "{%USERPROFILE}"; IconFilename: "{app}\chiptales.exe"; Comment: "Read-only chip card decoder"; Tasks: desktopicon

[Registry]
Root: HKCU; Subkey: "Environment"; ValueType: expandsz; ValueName: "Path"; ValueData: "{olddata};{app}"; Tasks: path; Check: NotInPath(ExpandConstant('{app}'))

[Run]
Filename: "{code:LaunchFile}"; Parameters: "{code:LaunchParameters}"; WorkingDir: "{%USERPROFILE}"; Description: "{cm:LaunchProgram,chiptales}"; Flags: postinstall nowait skipifsilent

[UninstallDelete]
Type: filesandordirs; Name: "{#TerminalFragments}"

[Code]
// Windows Terminal, when installed, opens chiptales in a tab with its name
// and icon: the installer adds a chiptales profile as a JSON fragment, and
// the shortcuts open that profile. Without Windows Terminal they start
// chiptales.exe in the classic console window, which shows its icon.
function TerminalExe: String;
begin
  Result := ExpandConstant('{localappdata}\Microsoft\WindowsApps\wt.exe');
end;

function LaunchFile(Param: String): String;
begin
  if FileExists(TerminalExe) then
    Result := TerminalExe
  else
    Result := ExpandConstant('{app}\chiptales.exe');
end;

function LaunchParameters(Param: String): String;
begin
  if FileExists(TerminalExe) then
    Result := '-p chiptales'
  else
    Result := '';
end;

// The profile GUID is the one Windows Terminal derives itself for the
// application "chiptales" and the profile "chiptales". closeOnExit is
// "always" because the interactive mode ends with the exit code of the last
// command, and a tab should not stay open after exit.
procedure WriteTerminalProfile;
var
  Exe: String;
  Json: TArrayOfString;
begin
  Exe := ExpandConstant('{app}\chiptales.exe');
  StringChangeEx(Exe, '\', '\\', True);
  SetArrayLength(Json, 13);
  Json[0] := '{';
  Json[1] := '  "profiles": [';
  Json[2] := '    {';
  Json[3] := '      "guid": "{166da0b9-2f6d-50e0-a672-61b05e708aa6}",';
  Json[4] := '      "name": "chiptales",';
  Json[5] := '      "commandline": "\"' + Exe + '\"",';
  Json[6] := '      "icon": "chiptales.ico",';
  Json[7] := '      "tabTitle": "chiptales",';
  Json[8] := '      "startingDirectory": "%USERPROFILE%",';
  Json[9] := '      "closeOnExit": "always"';
  Json[10] := '    }';
  Json[11] := '  ]';
  Json[12] := '}';
  SaveStringsToUTF8FileWithoutBOM(ExpandConstant('{#TerminalFragments}\chiptales.json'), Json, False);
end;

function NotInPath(Dir: String): Boolean;
var
  Path: String;
begin
  if not RegQueryStringValue(HKCU, 'Environment', 'Path', Path) then
    Result := True
  else
    Result := Pos(';' + Uppercase(Dir) + ';', ';' + Uppercase(Path) + ';') = 0;
end;

procedure RemoveFromPath(Dir: String);
var
  Path: String;
  P: Integer;
begin
  if not RegQueryStringValue(HKCU, 'Environment', 'Path', Path) then
    exit;
  P := Pos(';' + Uppercase(Dir) + ';', ';' + Uppercase(Path) + ';');
  if P = 0 then
    exit;
  if P > 1 then
    Delete(Path, P - 1, Length(Dir) + 1)
  else
    Delete(Path, 1, Length(Dir) + 1);
  RegWriteExpandStringValue(HKCU, 'Environment', 'Path', Path);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
    WriteTerminalProfile;
end;

// The uninstaller removes the program folder while its own files are still
// in the uninstall subfolder, so the folder is not empty yet; once they are
// gone, the empty folder goes too. RemoveDir never deletes a folder that
// still holds files.
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
    RemoveFromPath(ExpandConstant('{app}'));
  if CurUninstallStep = usDone then
  begin
    RemoveDir(ExpandConstant('{app}\uninstall'));
    RemoveDir(ExpandConstant('{app}'));
  end;
end;
