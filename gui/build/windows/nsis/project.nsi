Unicode true
SetCompressor /SOLID lzma
SetCompressorDictSize 32

####
## Please note: Template replacements don't work in this file. They are provided with default defines like
## mentioned underneath.
## If the keyword is not defined, "wails_tools.nsh" will populate them.
## If they are defined here, "wails_tools.nsh" will not touch them. This allows you to use this project.nsi manually
## from outside of Wails for debugging and development of the installer.
## 
## For development first make a wails nsis build to populate the "wails_tools.nsh":
## > wails build --target windows/amd64 --nsis
## Then you can call makensis on this file with specifying the path to your binary:
## For a AMD64 only installer:
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\app.exe
## For a ARM64 only installer:
## > makensis -DARG_WAILS_ARM64_BINARY=..\..\bin\app.exe
## For a installer with both architectures:
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\app-amd64.exe -DARG_WAILS_ARM64_BINARY=..\..\bin\app-arm64.exe
####
## The following information is taken from the wails_tools.nsh file, but they can be overwritten here.
####
## !define INFO_PROJECTNAME    "my-project" # Default "sample"
## !define INFO_COMPANYNAME    "My Company" # Default "My Company"
## !define INFO_PRODUCTNAME    "My Product Name" # Default "My Product"
## !define INFO_PRODUCTVERSION "1.0.0"     # Default "0.1.0"
## !define INFO_COPYRIGHT      "(c) Now, My Company" # Default "© 2026, My Company"
###
## !define PRODUCT_EXECUTABLE  "Application.exe"      # Default "${INFO_PROJECTNAME}.exe"
## !define UNINST_KEY_NAME     "UninstKeyInRegistry"  # Default "${INFO_COMPANYNAME}${INFO_PRODUCTNAME}"
####
## !define REQUEST_EXECUTION_LEVEL "admin"            # Default "admin"  see also https://nsis.sourceforge.io/Docs/Chapter4.html
## !define WAILS_INSTALL_SCOPE     "user"             # Default "machine" - set to "user" for per-user install ($LOCALAPPDATA) without UAC prompt
####
## Per-user install by default (no UAC prompt, required for silent in-app updates).
## Guarded so an explicit -DWAILS_INSTALL_SCOPE=machine on the makensis command line still wins.
####
!ifndef WAILS_INSTALL_SCOPE
    !define WAILS_INSTALL_SCOPE "user"
!endif
####
## Include the wails tools
####
!include "wails_tools.nsh"
!include "FileFunc.nsh"
!include "nsDialogs.nsh"

# The version information for this two must consist of 4 parts
VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} Installer"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

# Enable HiDPI support. https://nsis.sourceforge.io/Reference/ManifestDPIAware
ManifestDPIAware true

!include "MUI.nsh"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
# !define MUI_WELCOMEFINISHPAGE_BITMAP "resources\leftimage.bmp" #Include this to add a bitmap on the left side of the Welcome Page. Must be a size of 164x314
!define MUI_FINISHPAGE_NOAUTOCLOSE # Wait on the INSTFILES page so the user can take a look into the details of the installation steps
!define MUI_ABORTWARNING # This will warn the user if they exit from the installer.

!insertmacro MUI_PAGE_WELCOME # Welcome to the installer page.
# !insertmacro MUI_PAGE_LICENSE "resources\eula.txt" # Adds a EULA page to the installer
!insertmacro MUI_PAGE_DIRECTORY # In which folder install page.
Page custom TasksPageCreate TasksPageLeave # Additional shortcuts and integrations page.
!insertmacro MUI_PAGE_INSTFILES # Installing page.
!define MUI_FINISHPAGE_RUN "$INSTDIR\${PRODUCT_EXECUTABLE}" # Offers to launch the app once the install is done.
!define MUI_FINISHPAGE_RUN_TEXT "Launch ${INFO_PRODUCTNAME}"
!insertmacro MUI_PAGE_FINISH # Finished installation page.

!insertmacro MUI_UNPAGE_INSTFILES # Uninstalling page

!insertmacro MUI_LANGUAGE "English" # Set the Language of the installer

## The following two statements can be used to sign the installer and the uninstaller. The path to the binaries are provided in %1
#!uninstfinalize 'signtool --file "%1"'
#!finalize 'signtool --file "%1"'

Name "${INFO_PRODUCTNAME}"
OutFile "..\..\..\bin\${INFO_PROJECTNAME}-${ARCH}-installer.exe" # Name of the installer's file.
!if "${WAILS_INSTALL_SCOPE}" == "user"
    InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
!else
    InstallDir "$PROGRAMFILES64\${INFO_COMPANYNAME}\${INFO_PRODUCTNAME}"
!endif
ShowInstDetails show # This will always show the installation details.

Var IsUpdate              # "1" when launched by the in-app updater with /UPDATE
Var CmdLineParams
Var LegacyUninstallString # UninstallString of an old per-machine (HKLM) install
Var LegacyInstallDir
Var CreateStartMenuShortcut # "1" or "0" - create the Start Menu shortcut
Var CreateDesktopShortcut   # "1" or "0" - create the Desktop shortcut
Var RegisterProtocol        # "1" or "0" - register the fabrik:// URL protocol
Var PrevRegisterProtocol    # "1" or "0" or "" - protocol choice remembered by a previous install
Var TasksDialog
Var CheckboxStartMenu
Var CheckboxDesktop
Var CheckboxProtocol

Function .onInit
    !insertmacro wails.checkArchitecture

    # Detect /UPDATE (used by the GUI self-updater)
    StrCpy $IsUpdate "0"
    ${GetParameters} $CmdLineParams
    ClearErrors
    ${GetOptions} $CmdLineParams "/UPDATE" $0
    IfErrors wails_skip_update_flag
    StrCpy $IsUpdate "1"
wails_skip_update_flag:

    Call InitInstallOptions

    ${If} $IsUpdate == "1"
        # Updater mode: the old GUI must be closed before its exe can be overwritten
        Call WaitForAppExit
    ${Else}
        Call MigrateLegacyMachineInstall
    ${EndIf}
FunctionEnd

# Resolves the additional-task options for this run: preferences remembered by a previous install,
# optional CLI overrides for silent/scripted installs (/STARTMENU=0|1, /DESKTOP=0|1, /PROTOCOL=0|1)
# and upgrade detection, so /S /UPDATE never recreates a shortcut the user deleted on purpose.
Function InitInstallOptions
    !insertmacro wails.setShellContext
    SetRegView 64

    StrCpy $CreateStartMenuShortcut ""
    StrCpy $CreateDesktopShortcut ""
    StrCpy $RegisterProtocol ""
    StrCpy $PrevRegisterProtocol ""

    ReadRegStr $CreateStartMenuShortcut SHCTX "${UNINST_KEY}" "OptCreateStartMenu"
    ReadRegStr $CreateDesktopShortcut SHCTX "${UNINST_KEY}" "OptCreateDesktop"
    ReadRegStr $RegisterProtocol SHCTX "${UNINST_KEY}" "OptRegisterProtocol"
    StrCpy $PrevRegisterProtocol $RegisterProtocol
    # An UninstallString without Opt* keys is an upgrade from an older Fabrik that saved no choices.
    ReadRegStr $R0 SHCTX "${UNINST_KEY}" "UninstallString"

    # Start Menu shortcut: on by default, on upgrade only if the shortcut is still there.
    ${If} $CreateStartMenuShortcut == ""
        ${If} $IsUpdate == "1"
        ${OrIf} $R0 != ""
            StrCpy $CreateStartMenuShortcut "0"
            ${If} ${FileExists} "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
                StrCpy $CreateStartMenuShortcut "1"
            ${EndIf}
        ${Else}
            StrCpy $CreateStartMenuShortcut "1"
        ${EndIf}
    ${ElseIf} $IsUpdate == "1"
    ${AndIf} $CreateStartMenuShortcut == "1"
        StrCpy $CreateStartMenuShortcut "0"
        ${If} ${FileExists} "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
            StrCpy $CreateStartMenuShortcut "1"
        ${EndIf}
    ${EndIf}

    # Desktop shortcut: off by default, on upgrade only if the user had it and it still exists.
    ${If} $CreateDesktopShortcut == ""
        ${If} $IsUpdate == "1"
        ${OrIf} $R0 != ""
            StrCpy $CreateDesktopShortcut "0"
            ${If} ${FileExists} "$DESKTOP\${INFO_PRODUCTNAME}.lnk"
                StrCpy $CreateDesktopShortcut "1"
            ${EndIf}
        ${Else}
            StrCpy $CreateDesktopShortcut "0"
        ${EndIf}
    ${ElseIf} $IsUpdate == "1"
    ${AndIf} $CreateDesktopShortcut == "1"
        StrCpy $CreateDesktopShortcut "0"
        ${If} ${FileExists} "$DESKTOP\${INFO_PRODUCTNAME}.lnk"
            StrCpy $CreateDesktopShortcut "1"
        ${EndIf}
    ${EndIf}

    # fabrik:// protocol: registered by default, on upgrade detected from the class registration.
    ${If} $RegisterProtocol == ""
        ${If} $IsUpdate == "1"
        ${OrIf} $R0 != ""
            ReadRegStr $R1 SHCTX "Software\Classes\fabrik\shell\open\command" ""
            ${If} $R1 != ""
                StrCpy $RegisterProtocol "1"
            ${Else}
                StrCpy $RegisterProtocol "0"
            ${EndIf}
        ${Else}
            StrCpy $RegisterProtocol "1"
        ${EndIf}
    ${EndIf}

    # Silent/scripted installs: only "0" and "1" are accepted, anything else is ignored.
    ClearErrors
    ${GetOptions} $CmdLineParams "/STARTMENU=" $R1
    ${IfNot} ${Errors}
        ${If} $R1 == "0"
        ${OrIf} $R1 == "1"
            StrCpy $CreateStartMenuShortcut $R1
        ${EndIf}
    ${EndIf}
    ClearErrors
    ${GetOptions} $CmdLineParams "/DESKTOP=" $R1
    ${IfNot} ${Errors}
        ${If} $R1 == "0"
        ${OrIf} $R1 == "1"
            StrCpy $CreateDesktopShortcut $R1
        ${EndIf}
    ${EndIf}
    ClearErrors
    ${GetOptions} $CmdLineParams "/PROTOCOL=" $R1
    ${IfNot} ${Errors}
        ${If} $R1 == "0"
        ${OrIf} $R1 == "1"
            StrCpy $RegisterProtocol $R1
        ${EndIf}
    ${EndIf}

    SetRegView 64
FunctionEnd

# Waits until $INSTDIR\${PRODUCT_EXECUTABLE} can be opened for writing (i.e. the running GUI has exited).
# Tries up to 60 times, 500 ms apart. Silent: exit code 2. Interactive: asks the user to close Fabrik and retry.
Function WaitForAppExit
    StrCpy $2 0
    IfFileExists "$INSTDIR\${PRODUCT_EXECUTABLE}" wfae_try_open wfae_released

wfae_try_open:
    ClearErrors
    FileOpen $1 "$INSTDIR\${PRODUCT_EXECUTABLE}" a
    IfErrors wfae_locked
    FileClose $1
    Goto wfae_released

wfae_locked:
    IntOp $2 $2 + 1
    IntCmp $2 60 0 wfae_give_up wfae_give_up
    Sleep 500
    Goto wfae_try_open

wfae_give_up:
    IfSilent wfae_silent wfae_interactive
wfae_silent:
    SetErrorLevel 2
    Abort
wfae_interactive:
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Fabrik is still running. Close Fabrik, then click Retry to continue the update." IDRETRY wfae_retry
    Quit
wfae_retry:
    StrCpy $2 0
    Goto wfae_try_open

wfae_released:
FunctionEnd

# Finds an old per-machine install (HKLM, written by the pre-user-scope installer) and offers to remove it.
# The uninstall key name is the same as the current build's ${UNINST_KEY} (same INFO_* defines).
# Skipped for silent installs. Failure or cancellation never blocks the install.
Function MigrateLegacyMachineInstall
    IfSilent wfmi_done wfmi_check

wfmi_check:
    SetRegView 64
    ReadRegStr $LegacyUninstallString HKLM "${UNINST_KEY}" "UninstallString"
    ${If} $LegacyUninstallString == ""
        SetRegView 32
        ReadRegStr $LegacyUninstallString HKLM "${UNINST_KEY}" "UninstallString"
    ${EndIf}
    ${If} $LegacyUninstallString == ""
        Goto wfmi_done
    ${EndIf}

    MessageBox MB_YESNO|MB_ICONQUESTION "An older Fabrik installation for all users was found. Remove it now? (Recommended, otherwise two copies will be installed.)" IDNO wfmi_done

    # UninstallString is "<path>\uninstall.exe" (quoted). The parent dir is the old INSTDIR;
    # _?= tells the uninstaller to run in place so ShellExecute waits for it to finish.
    ${GetParent} $LegacyUninstallString $LegacyInstallDir
    StrCpy $LegacyInstallDir $LegacyInstallDir "" 1
    # The old uninstaller requires admin, so run it with the "runas" verb (UAC prompt).
    ExecShellWait "runas" '$LegacyUninstallString _?=$LegacyInstallDir'
    Goto wfmi_done

wfmi_done:
    SetRegView 64
FunctionEnd

Function .onInstSuccess
    # Relaunch the GUI only after an in-app update; normal (including silent deployment) installs stay quiet.
    ${If} $IsUpdate == "1"
        Exec '"$INSTDIR\${PRODUCT_EXECUTABLE}"'
    ${EndIf}
FunctionEnd

# Lets the user pick the additional tasks. Skipped automatically in silent installs, where the
# /STARTMENU=, /DESKTOP= and /PROTOCOL= switches or the remembered preferences decide instead.
Function TasksPageCreate
    !insertmacro MUI_HEADER_TEXT "Choose Additional Tasks" "Select which shortcuts and integrations should be set up."

    nsDialogs::Create 1018
    Pop $TasksDialog
    ${If} $TasksDialog == error
        Abort
    ${EndIf}

    ${NSD_CreateLabel} 0 0 100% 24u "Choose the additional tasks that ${INFO_PRODUCTNAME} should set up on this computer, then click Next."
    Pop $0

    ${NSD_CreateCheckbox} 0 34u 100% 12u "Create a &Start Menu shortcut"
    Pop $CheckboxStartMenu
    ${If} $CreateStartMenuShortcut == "1"
        ${NSD_SetState} $CheckboxStartMenu ${BST_CHECKED}
    ${Else}
        ${NSD_SetState} $CheckboxStartMenu ${BST_UNCHECKED}
    ${EndIf}

    ${NSD_CreateCheckbox} 0 48u 100% 12u "Create a &Desktop shortcut"
    Pop $CheckboxDesktop
    ${If} $CreateDesktopShortcut == "1"
        ${NSD_SetState} $CheckboxDesktop ${BST_CHECKED}
    ${Else}
        ${NSD_SetState} $CheckboxDesktop ${BST_UNCHECKED}
    ${EndIf}

    ${NSD_CreateCheckbox} 0 62u 100% 12u "Register &fabrik:// URL protocol"
    Pop $CheckboxProtocol
    ${If} $RegisterProtocol == "1"
        ${NSD_SetState} $CheckboxProtocol ${BST_CHECKED}
    ${Else}
        ${NSD_SetState} $CheckboxProtocol ${BST_UNCHECKED}
    ${EndIf}

    nsDialogs::Show
FunctionEnd

Function TasksPageLeave
    ${NSD_GetState} $CheckboxStartMenu $0
    ${If} $0 == ${BST_CHECKED}
        StrCpy $CreateStartMenuShortcut "1"
    ${Else}
        StrCpy $CreateStartMenuShortcut "0"
    ${EndIf}

    ${NSD_GetState} $CheckboxDesktop $0
    ${If} $0 == ${BST_CHECKED}
        StrCpy $CreateDesktopShortcut "1"
    ${Else}
        StrCpy $CreateDesktopShortcut "0"
    ${EndIf}

    ${NSD_GetState} $CheckboxProtocol $0
    ${If} $0 == ${BST_CHECKED}
        StrCpy $RegisterProtocol "1"
    ${Else}
        StrCpy $RegisterProtocol "0"
    ${EndIf}
FunctionEnd

Section
    !insertmacro wails.setShellContext

    !insertmacro wails.webview2runtime

    SetOutPath $INSTDIR
    
    !insertmacro wails.files
    !ifdef ARG_RTK_BINARY
        File "/oname=rtk.exe" "${ARG_RTK_BINARY}"
    !endif

    # A plain install follows the page choices exactly; /S /UPDATE only keeps what is already there.
    ${If} $CreateStartMenuShortcut == "1"
        CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    ${ElseIf} $IsUpdate != "1"
        Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    ${EndIf}

    ${If} $CreateDesktopShortcut == "1"
        CreateShortCut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    ${ElseIf} $IsUpdate != "1"
        Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"
    ${EndIf}

    !insertmacro wails.associateFiles
    !insertmacro wails.associateCustomProtocols
    ${If} $RegisterProtocol == "1"
        !insertmacro CUSTOM_PROTOCOL_ASSOCIATE "fabrik" "Fabrik link" "$\"$INSTDIR\${PRODUCT_EXECUTABLE},0$\"" "$\"$INSTDIR\${PRODUCT_EXECUTABLE}$\" $\"%1$\""
    ${ElseIf} $IsUpdate != "1"
        ${If} $PrevRegisterProtocol == "1"
            !insertmacro CUSTOM_PROTOCOL_UNASSOCIATE "fabrik"
        ${EndIf}
    ${EndIf}
    
    !insertmacro wails.writeUninstaller

    # Remember the choices so a later upgrade resolves them instead of guessing.
    SetRegView 64
    WriteRegStr SHCTX "${UNINST_KEY}" "OptCreateStartMenu" "$CreateStartMenuShortcut"
    WriteRegStr SHCTX "${UNINST_KEY}" "OptCreateDesktop" "$CreateDesktopShortcut"
    WriteRegStr SHCTX "${UNINST_KEY}" "OptRegisterProtocol" "$RegisterProtocol"
SectionEnd

Section "uninstall" 
    !insertmacro wails.setShellContext

    RMDir /r "$LOCALAPPDATA\io.w4y.fabrik\webview2" # Remove the WebView2 DataPath

    RMDir /r $INSTDIR

    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    !insertmacro wails.unassociateFiles
    !insertmacro wails.unassociateCustomProtocols
    !insertmacro CUSTOM_PROTOCOL_UNASSOCIATE "fabrik"

    !insertmacro wails.deleteUninstaller
SectionEnd
