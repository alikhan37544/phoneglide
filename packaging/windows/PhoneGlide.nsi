; PhoneGlide Windows installer (NSIS, per-user install, no admin required).
; Built in CI with:
;   makensis /DVERSION=1.1.0 /DOUTFILE=PhoneGlide-1.1.0-windows-amd64-setup.exe PhoneGlide.nsi
; Run from a staging directory containing PhoneGlide.exe, phoneglide.exe,
; README.txt, and icon.ico.

Unicode True
!include "MUI2.nsh"

!ifndef VERSION
  !define VERSION "1.1.0"
!endif
!ifndef OUTFILE
  !define OUTFILE "PhoneGlide-Setup.exe"
!endif

Name "PhoneGlide"
Caption "PhoneGlide ${VERSION} Setup"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\PhoneGlide"
InstallDirRegKey HKCU "Software\PhoneGlide" "InstallDir"
RequestExecutionLevel user
BrandingText "PhoneGlide ${VERSION}"

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\PhoneGlide Desktop.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Launch PhoneGlide"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Section "PhoneGlide" SecMain
  SectionIn RO
  SetOutPath "$INSTDIR"
  File "PhoneGlide Desktop.exe"
  File "phoneglide.exe"
  File "README.txt"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\PhoneGlide"
  CreateShortCut "$SMPROGRAMS\PhoneGlide\PhoneGlide.lnk" "$INSTDIR\PhoneGlide Desktop.exe" "" "$INSTDIR\PhoneGlide Desktop.exe" 0
  CreateShortCut "$SMPROGRAMS\PhoneGlide\Uninstall PhoneGlide.lnk" "$INSTDIR\Uninstall.exe"
  CreateShortCut "$DESKTOP\PhoneGlide.lnk" "$INSTDIR\PhoneGlide Desktop.exe" "" "$INSTDIR\PhoneGlide Desktop.exe" 0

  WriteRegStr HKCU "Software\PhoneGlide" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\PhoneGlide" "DisplayName" "PhoneGlide"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\PhoneGlide" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\PhoneGlide" "Publisher" "PhoneGlide"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\PhoneGlide" "DisplayIcon" "$INSTDIR\PhoneGlide Desktop.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\PhoneGlide" "UninstallString" "$\"$INSTDIR\Uninstall.exe$\""
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\PhoneGlide" "NoModify" "1"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\PhoneGlide" "NoRepair" "1"
SectionEnd

Section "Uninstall"
  Delete "$INSTDIR\PhoneGlide Desktop.exe"
  Delete "$INSTDIR\phoneglide.exe"
  Delete "$INSTDIR\README.txt"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"

  Delete "$SMPROGRAMS\PhoneGlide\PhoneGlide.lnk"
  Delete "$SMPROGRAMS\PhoneGlide\Uninstall PhoneGlide.lnk"
  RMDir "$SMPROGRAMS\PhoneGlide"
  Delete "$DESKTOP\PhoneGlide.lnk"

  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\PhoneGlide"
  DeleteRegKey HKCU "Software\PhoneGlide"
SectionEnd
