Unicode true
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"

!define WEBVIEW_KEY "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "Конвейер измерений"
OutFile "..\bin\Workbench-Setup-x64.exe"
InstallDir "$LOCALAPPDATA\Programs\InstrumentWorkbench"
RequestExecutionLevel user
SetCompressor lzma
ShowInstDetails show

!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Russian"

Section
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "Для приложения требуется Windows x64."
    Abort
  ${EndIf}

  SetRegView 32
  ReadRegStr $0 HKLM "${WEBVIEW_KEY}" "pv"
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    ReadRegStr $0 HKCU "${WEBVIEW_KEY}" "pv"
  ${EndIf}
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    InitPluginsDir
    File /oname=$PLUGINSDIR\webview.exe "..\.tools\webview.exe"
    ExecWait '"$PLUGINSDIR\webview.exe" /silent /install' $1
    ${If} $1 != 0
      MessageBox MB_ICONSTOP "Установка WebView2 завершилась с кодом $1."
      Abort
    ${EndIf}
  ${EndIf}

  SetOutPath "$INSTDIR"
  File "..\bin\Workbench.exe"
  SetOutPath "$INSTDIR\runtime\python"
  File /r "..\bin\runtime\python\*"
  SetOutPath "$INSTDIR"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Конвейер измерений.lnk" "$INSTDIR\Workbench.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\InstrumentWorkbench" "DisplayName" "Конвейер измерений"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\InstrumentWorkbench" "UninstallString" '"$INSTDIR\Uninstall.exe"'
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\Конвейер измерений.lnk"
  Delete "$INSTDIR\Workbench.exe"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir /r "$INSTDIR\runtime\python"
  RMDir "$INSTDIR\runtime"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\InstrumentWorkbench"
SectionEnd
