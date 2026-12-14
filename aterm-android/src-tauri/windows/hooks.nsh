; The sign-in return, dev.coilyco.treehouse:/signin, starts the app with the address.
!macro NSIS_HOOK_POSTINSTALL
  WriteRegStr HKCU "Software\Classes\dev.coilyco.treehouse" "" "URL:Treehouse"
  WriteRegStr HKCU "Software\Classes\dev.coilyco.treehouse" "URL Protocol" ""
  WriteRegStr HKCU "Software\Classes\dev.coilyco.treehouse\shell\open\command" "" '"$INSTDIR\Treehouse.exe" "%1"'
!macroend

!macro NSIS_HOOK_POSTUNINSTALL
  DeleteRegKey HKCU "Software\Classes\dev.coilyco.treehouse"
!macroend
