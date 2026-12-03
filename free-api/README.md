# Free-API (`freeapi`)

로컬에 설치된 AI CLI(`gemini`, `claude`, `codex`, `copilot`, `opencode`)와 무료 티어 LLM API를 단일 인터페이스와 자동 폴백 체인으로 묶어주는 Go CLI 및 로컬 HTTP 게이트웨이입니다.

- 원본 설계서: [maek_free_api-implementation_blueprint.md](file:///D:/labs/free-lab/modules.md_origin/maek_free_api-implementation_blueprint.md)

## 주요 기능
- **CLI 자동 탐지 및 비대화형 래핑:** `freeapi scan`으로 `$PATH` 내 AI CLI 탐색
- **자동 폴백 로테이션 (`Rotator`):** CLI 우선 실행 → 실패/한도 초과 시 무료 API(Gemini, Groq, Cerebras, Mistral, OpenRouter, Cohere, GitHub Models, Cloudflare)로 자동 전환
- **SQLite 대화 컨텍스트:** `~/.local/share/freeapi/conversations.db` 기반 멀티턴 유지
- **로컬 HTTP 게이트웨이:** `127.0.0.1:8080` (`/healthz`, `/freeapi/chat`, `/openapi.json`, `/swagger`)

## 디렉토리 구조
```text
free-api/
├── main.go
├── go.mod / Makefile
├── cmd/               # Cobra CLI 명령 (chat, scan, setup, providers, models, history, export, config, server, version)
└── internal/
    ├── models/        # 공용 요청/응답 타입
    ├── config/        # ~/.config/freeapi/config.yaml 및 ENV 오버라이드
    ├── context/       # SQLite 저장소 및 슬라이딩 윈도우
    ├── provider/      # CLI 래퍼, API 클라이언트, Registry, Rotator
    └── server/        # HTTP 핸들러 & Swagger UI
```

## 빠른 시작 (Go 1.22+ 필요)
1. **API 키 설정:** 루트의 [keys.conf.example](file:///D:/labs/free-lab/keys.conf.example)을 `D:\labs\free-lab\keys.conf`로 복사하고 사용할 키만 입력합니다. (우선순위: OS 환경변수 > `keys.conf` > `~/.config/freeapi/config.yaml`)
2. **빌드 & 실행:**
```powershell
cd D:\labs\free-lab\free-api
go mod tidy
go test -v ./...
go build -o freeapi.exe .
.\freeapi.exe scan
.\freeapi.exe providers test
```
