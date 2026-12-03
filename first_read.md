1. free-api/ (POST http://127.0.0.1:8080/freeapi/chat)
구현 상태: freeapi.exe server를 띄우면 바로 REST API(POST /freeapi/chat, GET /healthz, GET /swagger)로 호출할 수 있게 구현 및 빌드 완료되었습니다.
바로 쓰려면 필요한 것:
Claude Pro(claude CLI)를 쓰실 경우: 현재 PC에 claude CLI가 미설치(NOT_FOUND) 상태이므로, Claude Code CLI 설치 및 로그인이 필요합니다.
다른 엔진을 쓰실 경우: 이미 감지된 copilot CLI를 쓰거나, keys.conf에 무료 API 키(GEMINI_API_KEY, GROQ_API_KEY 등)를 1개 이상 넣으면 지금 바로 API로 호출 가능합니다.


2. decoupled-pipeline/ (GET http://127.0.0.1:8000/api/v1/items)
구현 상태: 1단계 실행기(runner.py), 감시 워커(worker-py / worker-node), 2차 백엔드 API(web_service/server.py)까지 모두 구현되어 있습니다.
바로 쓰려면 필요한 것:
worker-py(pip install -r decoupled-pipeline/worker-py/requirements.txt) 또는 worker-node(npm.cmd install) 패키지 설치 1회
Phase 1에서 claude CLI를 실행하려면 마찬가지로 claude CLI 설치/로그인 필요
(참고: web_service/server.py는 POST /api/v1/ingest와 GET /api/v1/items를 제공하는 경량 JSON 파일 기반 테스트 서버이므로, 실제 서비스용 필터링/DB 저장이 필요하면 목적에 맞게 엔드포인트를 확장하시면 됩니다.)


```
$bin = "$env:USERPROFILE\.local\bin"
$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($userPath -notlike "*$bin*") {
    [Environment]::SetEnvironmentVariable("Path", "$userPath;$bin", "User")
}
$env:Path = "$bin;$env:Path"

claude
```


Swagger UI (브라우저에서 바로 테스트 가능): http://127.0.0.1:8080/swagger
헬스체크: http://127.0.0.1:8080/healthz
OpenAPI 스펙: http://127.0.0.1:8080/openapi.json
채팅 API (POST 전용): http://127.0.0.1:8080/freeapi/chat

브라우저 주소창에 http://127.0.0.1:8080/swagger를 입력하시면 Swagger UI 화면에서 POST /freeapi/chat을 바로 눌러 테스트해 보실 수 있습니다.