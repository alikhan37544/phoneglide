; PhoneGlide Windows installer (NSIS, per-user install, no admin required).
; Built in CI with:
;   makensis /DVERSION=1.2.0 /DOUTFILE=PhoneGlide-1.2.0-windows-amd64-setup.exe PhoneGlide.nsi
; Run from a staging directory containing PhoneGlide Desktop.exe, phoneglide.exe,
; README.txt, LICENSE.txt, icon.ico, stop-phoneglide.ps1, and install-webview2.ps1.

Unicode True
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "nsDialogs.nsh"
!include "FileFunc.nsh"
!include "x64.nsh"

!ifndef VERSION
  !define VERSION "1.2.0"
!endif
!ifndef VERSION_QUAD
  !define VERSION_QUAD "${VERSION}.0"
!endif
!ifndef OUTFILE
  !define OUTFILE "PhoneGlide-Setup.exe"
!endif

!define APP_NAME "PhoneGlide"
!define PROJECT_URL "https://github.com/alikhan37544/phoneglide"
!define WEBVIEW2_URL "https://developer.microsoft.com/microsoft-edge/webview2/"
!define WEBVIEW2_GUID "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\PhoneGlide"
!define APP_REG_KEY "Software\PhoneGlide"
!define APP_PATH_CLI_KEY "Software\Microsoft\Windows\CurrentVersion\App Paths\phoneglide.exe"
!define APP_PATH_DESKTOP_KEY "Software\Microsoft\Windows\CurrentVersion\App Paths\PhoneGlide Desktop.exe"

VIProductVersion "${VERSION_QUAD}"
VIAddVersionKey /LANG=1033 "ProductName" "PhoneGlide"
VIAddVersionKey /LANG=1033 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=1033 "FileDescription" "PhoneGlide Setup"
VIAddVersionKey /LANG=1033 "FileVersion" "${VERSION_QUAD}"
VIAddVersionKey /LANG=1033 "CompanyName" "PhoneGlide"
VIAddVersionKey /LANG=1033 "LegalCopyright" "Copyright (c) 2026 Ali Khan. MIT License."
VIAddVersionKey /LANG=1033 "OriginalFilename" "PhoneGlide-Setup.exe"

Name "PhoneGlide"
Caption "PhoneGlide ${VERSION} Setup"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\PhoneGlide"
InstallDirRegKey HKCU "${APP_REG_KEY}" "InstallDir"
RequestExecutionLevel user
BrandingText "PhoneGlide ${VERSION}"

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\PhoneGlide Desktop.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Launch PhoneGlide"
!define MUI_FINISHPAGE_SHOWREADME "$INSTDIR\README.txt"
!define MUI_FINISHPAGE_SHOWREADME_TEXT "Show README (usage, data paths, uninstall)"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "LICENSE.txt"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
UninstPage custom un.DataPageCreate un.DataPageLeave
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Var IsSilent
Var WebView2Found
Var UnRemoveData
Var DataPageDialog
Var DataCheckbox
Var DeleteTarget
Var DeleteResult
Var DeleteAttempts
Var DeleteFailures
Var ConfigDir
Var StopResult

; ---------------------------------------------------------------------------
; Process shutdown, deletion retry, and WebView2 helpers
; ---------------------------------------------------------------------------

!macro RunStopPhoneGlideHelper
  InitPluginsDir
  File /oname=$PLUGINSDIR\stop-phoneglide.ps1 "stop-phoneglide.ps1"
  nsExec::ExecToLog /TIMEOUT=30000 'powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$PLUGINSDIR\stop-phoneglide.ps1" -StopTools'
  Pop $StopResult
  DetailPrint "PhoneGlide process stop helper exit code: $StopResult"
  ; Fallback if PowerShell is restricted or a process is still shutting down.
  nsExec::ExecToLog 'taskkill /IM "PhoneGlide Desktop.exe" /T /F'
  Pop $StopResult
  nsExec::ExecToLog 'taskkill /IM "phoneglide-desktop.exe" /T /F'
  Pop $StopResult
  nsExec::ExecToLog 'taskkill /IM "phoneglide.exe" /T /F'
  Pop $StopResult
  Sleep 250
!macroend

Function StopPhoneGlideProcesses
  DetailPrint "Stopping running PhoneGlide Desktop and phoneglide processes..."
  !insertmacro RunStopPhoneGlideHelper
FunctionEnd

Function un.StopPhoneGlideProcesses
  DetailPrint "Stopping running PhoneGlide Desktop and phoneglide processes..."
  !insertmacro RunStopPhoneGlideHelper
FunctionEnd

Function CheckWebView2
  StrCpy $WebView2Found "0"
  ${If} ${RunningX64}
    SetRegView 64
    ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_GUID}" "pv"
    ${If} $0 != ""
    ${AndIf} $0 != "0.0.0.0"
      StrCpy $WebView2Found "1"
    ${EndIf}
    ${If} $WebView2Found == "0"
      ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_GUID}" "pv"
      ${If} $0 != ""
      ${AndIf} $0 != "0.0.0.0"
        StrCpy $WebView2Found "1"
      ${EndIf}
    ${EndIf}
    ${If} $WebView2Found == "0"
      ReadRegStr $0 HKCU "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_GUID}" "pv"
      ${If} $0 != ""
      ${AndIf} $0 != "0.0.0.0"
        StrCpy $WebView2Found "1"
      ${EndIf}
    ${EndIf}
  ${EndIf}
  SetRegView 32
  ${If} $WebView2Found == "0"
    ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_GUID}" "pv"
    ${If} $0 != ""
    ${AndIf} $0 != "0.0.0.0"
      StrCpy $WebView2Found "1"
    ${EndIf}
  ${EndIf}
  ${If} $WebView2Found == "0"
    ReadRegStr $0 HKCU "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_GUID}" "pv"
    ${If} $0 != ""
    ${AndIf} $0 != "0.0.0.0"
      StrCpy $WebView2Found "1"
    ${EndIf}
  ${EndIf}
  SetRegView 32
FunctionEnd

Function EnsureWebView2
  Call CheckWebView2
  ${If} $WebView2Found == "1"
    DetailPrint "Microsoft Edge WebView2 Runtime detected."
    Return
  ${EndIf}
  DetailPrint "Microsoft Edge WebView2 Runtime was not found."
  StrCpy $R2 "0"
  ${If} $IsSilent == "1"
    StrCpy $R2 "1"
  ${Else}
    MessageBox MB_YESNO|MB_ICONEXCLAMATION "PhoneGlide uses the Microsoft Edge WebView2 Runtime to display its window.$\r$\n$\r$\nWebView2 Runtime was not found on this PC. Download and install it now from Microsoft? (Requires an internet connection.)$\r$\n$\r$\nIf you choose No, setup continues, but PhoneGlide will not start until WebView2 is installed from:$\r$\n${WEBVIEW2_URL}" IDYES pgWebViewYes IDNO pgWebViewNo
    Goto pgWebViewChoiceDone
  pgWebViewYes:
    StrCpy $R2 "1"
    Goto pgWebViewChoiceDone
  pgWebViewNo:
    StrCpy $R2 "0"
  pgWebViewChoiceDone:
  ${EndIf}

  ${If} $R2 != "1"
    ${If} $IsSilent == "1"
      DetailPrint "ERROR: Microsoft Edge WebView2 Runtime is missing. Install it from ${WEBVIEW2_URL}."
      SetErrorLevel 2
    ${Else}
      MessageBox MB_OK|MB_ICONEXCLAMATION "Microsoft Edge WebView2 Runtime is required for PhoneGlide.$\r$\n$\r$\nInstall it manually from:$\r$\n${WEBVIEW2_URL}$\r$\n$\r$\nThen run PhoneGlide setup again. Setup will continue, but PhoneGlide will not start until WebView2 is installed."
    ${EndIf}
    Return
  ${EndIf}

  DetailPrint "Downloading and installing Microsoft Edge WebView2 Runtime..."
  InitPluginsDir
  File /oname=$PLUGINSDIR\install-webview2.ps1 "install-webview2.ps1"
  StrCpy $R3 ""
  IfFileExists "$EXEDIR\MicrosoftEdgeWebView2Setup.exe" 0 pgNoLocalWebView2Bootstrapper
  StrCpy $R3 "$\"$EXEDIR\MicrosoftEdgeWebView2Setup.exe$\""
  pgNoLocalWebView2Bootstrapper:
  nsExec::ExecToLog /TIMEOUT=300000 'powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$PLUGINSDIR\install-webview2.ps1" $R3'
  Pop $R4
  DetailPrint "WebView2 bootstrapper helper exit code: $R4"
  Call CheckWebView2
  ${If} $WebView2Found == "1"
    DetailPrint "Microsoft Edge WebView2 Runtime installed."
    Return
  ${EndIf}
  ${If} $IsSilent == "1"
    DetailPrint "ERROR: WebView2 Runtime is still missing. Install it from ${WEBVIEW2_URL}."
    SetErrorLevel 2
  ${Else}
    MessageBox MB_OK|MB_ICONEXCLAMATION "PhoneGlide could not install Microsoft Edge WebView2 Runtime automatically.$\r$\n$\r$\nInstall it manually from:$\r$\n${WEBVIEW2_URL}$\r$\n$\r$\nThen run PhoneGlide setup again. Setup will continue, but PhoneGlide will not start until WebView2 is installed."
  ${EndIf}
FunctionEnd

; Deletes a file with retries. Input: $DeleteTarget. Output: $DeleteResult (0 ok, 1 failed).
Function un.DeleteFileWithRetry
  StrCpy $DeleteResult "1"
  StrCpy $DeleteAttempts "0"
  IfFileExists "$DeleteTarget" pgDeleteFileLoop pgDeleteFileMissing
  pgDeleteFileLoop:
    ClearErrors
    Delete "$DeleteTarget"
    IfErrors 0 pgDeleteFileSuccess
    IfFileExists "$DeleteTarget" 0 pgDeleteFileSuccess
    IntOp $DeleteAttempts $DeleteAttempts + 1
    IntCmp $DeleteAttempts 10 pgDeleteFileGiveUp 0 pgDeleteFileGiveUp
    Sleep 400
    Goto pgDeleteFileLoop
  pgDeleteFileSuccess:
    StrCpy $DeleteResult "0"
    Return
  pgDeleteFileMissing:
    StrCpy $DeleteResult "0"
    Return
  pgDeleteFileGiveUp:
FunctionEnd

; Removes an empty directory with retries. Input: $DeleteTarget. Output: $DeleteResult (0 ok, 1 failed).
Function un.RemoveDirWithRetry
  StrCpy $DeleteResult "1"
  StrCpy $DeleteAttempts "0"
  pgRemoveDirLoop:
    ClearErrors
    RMDir "$DeleteTarget"
    IfErrors 0 pgRemoveDirSuccess
    IfFileExists "$DeleteTarget\*.*" pgRemoveDirRetry
    StrCpy $DeleteResult "0"
    Return
  pgRemoveDirRetry:
    IntOp $DeleteAttempts $DeleteAttempts + 1
    IntCmp $DeleteAttempts 10 pgRemoveDirGiveUp 0 pgRemoveDirGiveUp
    Sleep 400
    Goto pgRemoveDirLoop
  pgRemoveDirSuccess:
    StrCpy $DeleteResult "0"
  pgRemoveDirGiveUp:
FunctionEnd

; Removes a directory tree with retries. Input: $DeleteTarget. Output: $DeleteResult (0 ok, 1 failed).
Function un.RemoveTreeWithRetry
  StrCpy $DeleteResult "1"
  StrCpy $DeleteAttempts "0"
  pgRemoveTreeLoop:
    ClearErrors
    RMDir /r "$DeleteTarget"
    IfFileExists "$DeleteTarget\*.*" pgRemoveTreeRetry
    ClearErrors
    RMDir "$DeleteTarget"
    IfFileExists "$DeleteTarget\*.*" pgRemoveTreeRetry
    StrCpy $DeleteResult "0"
    Return
  pgRemoveTreeRetry:
    IntOp $DeleteAttempts $DeleteAttempts + 1
    IntCmp $DeleteAttempts 12 pgRemoveTreeGiveUp 0 pgRemoveTreeGiveUp
    Sleep 500
    Goto pgRemoveTreeLoop
  pgRemoveTreeGiveUp:
FunctionEnd

!macro UninstallDeleteFile FILE
  StrCpy $DeleteTarget "${FILE}"
  Call un.DeleteFileWithRetry
  ${If} $DeleteResult != "0"
    IntOp $DeleteFailures $DeleteFailures + 1
    DetailPrint "Could not remove file: ${FILE}"
  ${EndIf}
!macroend

; ---------------------------------------------------------------------------
; Installer initialization and pages
; ---------------------------------------------------------------------------

Function .onInit
  StrCpy $IsSilent "0"
  IfSilent pgInitSilent
  Goto pgInitDone
  pgInitSilent:
    StrCpy $IsSilent "1"
  pgInitDone:
FunctionEnd

Section "PhoneGlide" SecMain
  SectionIn RO
  SetShellVarContext current
  Call StopPhoneGlideProcesses
  Call EnsureWebView2

  SetOutPath "$INSTDIR"
  SetOverwrite on
  File "PhoneGlide Desktop.exe"
  File "phoneglide.exe"
  File "README.txt"
  File "LICENSE.txt"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\PhoneGlide"
  CreateShortCut "$SMPROGRAMS\PhoneGlide\PhoneGlide.lnk" "$INSTDIR\PhoneGlide Desktop.exe" "" "$INSTDIR\PhoneGlide Desktop.exe" 0
  CreateShortCut "$SMPROGRAMS\PhoneGlide\Uninstall PhoneGlide.lnk" "$INSTDIR\Uninstall.exe"
  CreateShortCut "$DESKTOP\PhoneGlide.lnk" "$INSTDIR\PhoneGlide Desktop.exe" "" "$INSTDIR\PhoneGlide Desktop.exe" 0

  WriteRegStr HKCU "${APP_REG_KEY}" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "PhoneGlide"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "PhoneGlide"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$\"$INSTDIR\PhoneGlide Desktop.exe$\",0"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" "$\"$INSTDIR\Uninstall.exe$\""
  WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" "$\"$INSTDIR\Uninstall.exe$\" /S"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "URLInfoAbout" "${PROJECT_URL}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "HelpLink" "${PROJECT_URL}/blob/main/docs/INSTALL.md"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "URLUpdateInfo" "${PROJECT_URL}/releases"
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" "1"
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" "1"

  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "EstimatedSize" $0

  ; App Paths (per-user, no PATH modification). Full CLI path is documented in
  ; README.txt and docs/INSTALL.md: %LOCALAPPDATA%\Programs\PhoneGlide\phoneglide.exe
  WriteRegStr HKCU "${APP_PATH_CLI_KEY}" "" "$INSTDIR\phoneglide.exe"
  WriteRegStr HKCU "${APP_PATH_CLI_KEY}" "Path" "$INSTDIR"
  WriteRegStr HKCU "${APP_PATH_DESKTOP_KEY}" "" "$INSTDIR\PhoneGlide Desktop.exe"
  WriteRegStr HKCU "${APP_PATH_DESKTOP_KEY}" "Path" "$INSTDIR"
SectionEnd

; ---------------------------------------------------------------------------
; Uninstaller
; ---------------------------------------------------------------------------

Function un.onInit
  StrCpy $IsSilent "0"
  IfSilent pgUnInitSilent
  Goto pgUnInitSilentDone
  pgUnInitSilent:
    StrCpy $IsSilent "1"
  pgUnInitSilentDone:
  StrCpy $UnRemoveData "0"
  ${GetParameters} $R0
  ClearErrors
  ${GetOptions} $R0 "/DELETEUSERDATA" $R1
  IfErrors pgUnNoDeleteFlag
    StrCpy $UnRemoveData "1"
  pgUnNoDeleteFlag:
  ClearErrors
  ${GetOptions} $R0 "/KEEPUSERDATA" $R1
  IfErrors pgUnNoKeepFlag
    StrCpy $UnRemoveData "0"
  pgUnNoKeepFlag:
FunctionEnd

Function un.DataPageCreate
  !insertmacro MUI_HEADER_TEXT "Remove PhoneGlide data?" "Choose whether to keep or delete your settings, remembered devices, token, and downloaded tools."
  nsDialogs::Create 1018
  Pop $DataPageDialog
  ${If} $DataPageDialog == error
    Abort
  ${EndIf}
  ${NSD_CreateLabel} 0 0 100% 38u "PhoneGlide stores settings, remembered devices, the local API token, and downloaded phone tools in:$\r$\n$APPDATA\phoneglide"
  Pop $R0
  ${NSD_CreateCheckbox} 0 46u 100% 24u "Also remove my PhoneGlide data and downloaded tools (settings, remembered devices, token, tools)"
  Pop $DataCheckbox
  ${If} $UnRemoveData == "1"
    ${NSD_Check} $DataCheckbox
  ${Else}
    ${NSD_Uncheck} $DataCheckbox
  ${EndIf}
  nsDialogs::Show
FunctionEnd

Function un.DataPageLeave
  ${NSD_GetState} $DataCheckbox $R0
  ${If} $R0 == "1"
    StrCpy $UnRemoveData "1"
  ${Else}
    StrCpy $UnRemoveData "0"
  ${EndIf}
FunctionEnd

Section "Uninstall"
  SetShellVarContext current
  StrCpy $DeleteFailures "0"
  Call un.StopPhoneGlideProcesses

  !insertmacro UninstallDeleteFile "$INSTDIR\PhoneGlide Desktop.exe"
  !insertmacro UninstallDeleteFile "$INSTDIR\phoneglide.exe"
  !insertmacro UninstallDeleteFile "$INSTDIR\README.txt"
  !insertmacro UninstallDeleteFile "$INSTDIR\LICENSE.txt"
  !insertmacro UninstallDeleteFile "$INSTDIR\Uninstall.exe"

  !insertmacro UninstallDeleteFile "$SMPROGRAMS\PhoneGlide\PhoneGlide.lnk"
  !insertmacro UninstallDeleteFile "$SMPROGRAMS\PhoneGlide\Uninstall PhoneGlide.lnk"
  !insertmacro UninstallDeleteFile "$DESKTOP\PhoneGlide.lnk"

  StrCpy $DeleteTarget "$SMPROGRAMS\PhoneGlide"
  Call un.RemoveDirWithRetry
  ${If} $DeleteResult != "0"
    IntOp $DeleteFailures $DeleteFailures + 1
    DetailPrint "Could not remove folder: $SMPROGRAMS\PhoneGlide"
  ${EndIf}

  StrCpy $DeleteTarget "$INSTDIR"
  Call un.RemoveDirWithRetry
  ${If} $DeleteResult != "0"
    IntOp $DeleteFailures $DeleteFailures + 1
    DetailPrint "Could not remove folder: $INSTDIR"
  ${EndIf}

  DeleteRegKey HKCU "${APP_PATH_CLI_KEY}"
  DeleteRegKey HKCU "${APP_PATH_DESKTOP_KEY}"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  DeleteRegKey HKCU "${APP_REG_KEY}"

  ${If} $UnRemoveData == "1"
    DetailPrint "Removing PhoneGlide data and downloaded tools..."
    ReadEnvStr $ConfigDir "PHONEGLIDE_CONFIG_DIR"
    ${If} $ConfigDir == ""
      StrCpy $ConfigDir "$APPDATA\phoneglide"
    ${EndIf}
    StrCpy $DeleteTarget "$ConfigDir"
    Call un.RemoveTreeWithRetry
    ${If} $DeleteResult != "0"
      IntOp $DeleteFailures $DeleteFailures + 1
      DetailPrint "Could not remove data folder: $ConfigDir"
    ${Else}
      DetailPrint "Removed data folder: $ConfigDir"
    ${EndIf}
  ${Else}
    DetailPrint "Keeping PhoneGlide app data at $APPDATA\phoneglide"
  ${EndIf}

  ${If} $DeleteFailures > 0
    SetErrorLevel 1
    ${If} $IsSilent != "1"
      MessageBox MB_OK|MB_ICONEXCLAMATION "Some PhoneGlide files or folders could not be removed.$\r$\n$\r$\nMake sure PhoneGlide is not running, then delete the remaining items manually:$\r$\n$INSTDIR$\r$\n$\r$\nIf you chose to remove app data, also check:$\r$\n$APPDATA\phoneglide$\r$\n$\r$\nThe uninstaller retried each removal before showing this message."
    ${EndIf}
  ${EndIf}
SectionEnd
