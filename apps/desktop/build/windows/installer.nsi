; The Windows installer. Everything it is told is given on the command line by
; the packaging workflow.

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
; Windows reads a version as four numbers, so it is given one alongside the
; name the person sees.
!ifndef NUMERIC_VERSION
  !define NUMERIC_VERSION "0.0.0.0"
!endif
!ifndef NOTES
  !error "NOTES is the numen-notes.exe to install"
!endif
; The drawing is installed beside the program, and the Start Menu shortcut and
; the entry in the list of installed programs point at it there.
!ifndef NOTES_ICON
  !error "NOTES_ICON is the numen-notes.ico to install"
!endif
; The two windows ship together, one version, one installer.
!ifndef CARDS
  !error "CARDS is the numen-cards.exe to install"
!endif
; The cards window has an icon of its own. The drawing is installed
; beside the program, and the Start Menu shortcut points at it there.
!ifndef CARDS_ICON
  !error "CARDS_ICON is the numen-cards.ico to install"
!endif
!ifndef WEBVIEW2
  !error "WEBVIEW2 is the Microsoft bootstrapper to carry"
!endif
!ifndef OUTFILE
  !error "OUTFILE is the installer to write"
!endif

; The installer and the uninstaller use the program icon.
!define MUI_ICON "${NOTES_ICON}"
!define MUI_UNICON "${NOTES_ICON}"

!include "MUI2.nsh"
!include "x64.nsh"
!include "LogicLib.nsh"

Name "Numen"
OutFile "${OUTFILE}"
Unicode true
RequestExecutionLevel admin
InstallDir "$PROGRAMFILES64\Numen"
InstallDirRegKey HKLM "Software\Numen" "InstallDir"

VIProductVersion "${NUMERIC_VERSION}"
VIAddVersionKey "ProductName" "Numen"
VIAddVersionKey "CompanyName" "Jiva Studio"
VIAddVersionKey "FileDescription" "Numen"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Jiva Studio"

!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

; The window draws through Edge's engine, which Windows 11 and most of Windows
; 10 already carry. A machine without it is handed Microsoft's own installer.
Section "-WebView2"
  ReadRegStr $0 HKLM \
    "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKCU \
      "SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  ${EndIf}
  ${If} $0 == ""
    DetailPrint "Installing the WebView2 runtime"
    SetOutPath "$PLUGINSDIR"
    File "/oname=webview2.exe" "${WEBVIEW2}"
    ExecWait '"$PLUGINSDIR\webview2.exe" /silent /install' $1
    ${If} $1 != 0
      MessageBox MB_OK|MB_ICONEXCLAMATION \
        "The WebView2 runtime could not be installed. Numen will not open a window until it is."
    ${EndIf}
  ${EndIf}
SectionEnd

Section "Numen"
  ; The program is installed for the machine, so its shortcuts belong to every
  ; person on it and not to whoever answered the elevation prompt.
  SetShellVarContext all

  ; A build from before the windows were named Numen Notes and Numen Cards
  ; installed them under other names, and its shortcuts would keep starting it.
  Delete "$INSTDIR\numen.exe"
  Delete "$INSTDIR\numen-flashcards.exe"
  Delete "$INSTDIR\numen.ico"
  Delete "$INSTDIR\numen-flashcards.ico"
  Delete "$SMPROGRAMS\Numen.lnk"
  Delete "$SMPROGRAMS\Numen Flashcards.lnk"

  SetOutPath "$INSTDIR"
  File "/oname=numen-notes.exe" "${NOTES}"
  File "/oname=numen-cards.exe" "${CARDS}"
  File "/oname=numen-notes.ico" "${NOTES_ICON}"
  File "/oname=numen-cards.ico" "${CARDS_ICON}"

!ifdef PLUGINS_DIR
  SetOutPath "$INSTDIR\plugins"
  File /r "${PLUGINS_DIR}\*.*"
!endif

  WriteRegStr HKLM "Software\Numen" "InstallDir" "$INSTDIR"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateShortcut "$SMPROGRAMS\Numen Notes.lnk" "$INSTDIR\numen-notes.exe" \
    "" "$INSTDIR\numen-notes.ico"
  CreateShortcut "$SMPROGRAMS\Numen Cards.lnk" "$INSTDIR\numen-cards.exe" \
    "" "$INSTDIR\numen-cards.ico"

  !define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Numen"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayName" "Numen"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\numen-notes.ico"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "Publisher" "Jiva Studio"
  WriteRegStr HKLM "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKLM "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegDWORD HKLM "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINSTALL_KEY}" "NoRepair" 1
SectionEnd

; A vault is a folder of the person's own and is left where it is.
Section "Uninstall"
  ; The uninstaller runs as its own program and starts on the person running
  ; it, so it is told again where the shortcuts were written.
  SetShellVarContext all

  Delete "$INSTDIR\numen-notes.exe"
  Delete "$INSTDIR\numen-cards.exe"
  Delete "$INSTDIR\numen-notes.ico"
  Delete "$INSTDIR\numen-cards.ico"
  RMDir /r "$INSTDIR\plugins"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\Numen Notes.lnk"
  Delete "$SMPROGRAMS\Numen Cards.lnk"
  DeleteRegKey HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\Numen"
  DeleteRegKey HKLM "Software\Numen"
SectionEnd
