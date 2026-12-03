@echo off
chcp 65001 >nul
set "PATH=%USERPROFILE%\.local\bin;C:\Program Files\Go\bin;%PATH%"

echo ==================================================
echo   Safe-Router Local Gateway (http://127.0.0.1:8080)
echo ==================================================
echo   - Swagger UI : http://127.0.0.1:8080/swagger
echo   - Healthz    : http://127.0.0.1:8080/healthz
echo   - OpenAI     : POST http://127.0.0.1:8080/v1/chat/completions
echo ==================================================
echo.

cd /d "%~dp0safe-router"
if not exist "saferouter.exe" (
    echo [INFO] saferouter.exe not found. Building...
    go build -o saferouter.exe .
)
saferouter.exe server
pause
