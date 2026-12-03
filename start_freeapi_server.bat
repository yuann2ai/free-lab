@echo off
chcp 65001 >nul
set "PATH=%USERPROFILE%\.local\bin;C:\Program Files\Go\bin;%PATH%"

echo ==================================================
echo   Free-API Local Gateway (http://127.0.0.1:8080)
echo ==================================================
echo   - Swagger UI : http://127.0.0.1:8080/swagger
echo   - Healthz    : http://127.0.0.1:8080/healthz
echo   - Chat API   : POST http://127.0.0.1:8080/freeapi/chat
echo   - Anthropic  : POST http://127.0.0.1:8080/v1/messages
echo   - OpenAI     : POST http://127.0.0.1:8080/v1/chat/completions
echo ==================================================
echo.

cd /d "%~dp0free-api"
if not exist "freeapi.exe" (
    echo [INFO] freeapi.exe not found. Building...
    go build -o freeapi.exe .
)
.\freeapi.exe server
pause
