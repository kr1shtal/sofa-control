@echo off
set EAS_NO_VCS=1
cd /d "%~dp0mobile"
echo ============================================================
echo   Sofa Control — Standalone Android APK Builder
echo ============================================================
echo.

call npx.cmd --yes eas-cli@latest whoami >nul 2>&1
if errorlevel 1 (
    echo [1/2] Please log in to your free Expo account
    echo       ^(If you don't have one yet, sign up free at https://expo.dev/signup^)
    echo.
    call npx.cmd --yes eas-cli@latest login
    if errorlevel 1 (
        echo.
        echo Login cancelled or failed.
        pause
        exit /b 1
    )
)

echo.
echo [2/2] Starting cloud APK build ^(profile: preview^)...
echo       Press Y / Enter if prompted to initialize the EAS project or generate an Android keystore.
echo       When finished, EAS will print a QR code + direct .apk download link for your phone!
echo.
call npx.cmd --yes eas-cli@latest build -p android --profile preview
echo.
pause
