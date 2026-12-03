# Safe-Router (`saferouter`)

**이용약관(ToS) 완전 준수형** 로컬 LLM + 공식 무료 티어 개발자 API 라우터이자 OpenAI 호환 로컬 HTTP 게이트웨이입니다. 소비자 구독 세션/OAuth 스크래핑을 일절 사용하지 않고, 로컬 추론 엔진(Ollama / LM Studio)과 공식 API 키만 사용합니다.

- 원본 설계서: [Safe_Router-tos_compliant_ai_router_implementation_blueprint.md](file:///D:/labs/free-lab/modules.md_origin/Safe_Router-tos_compliant_ai_router_implementation_blueprint.md)

## 핵심 보안/정책 가드레일
- **로컬 LLM 최우선 (`TierLocal` → `TierFreeAPI`):** Ollama(`11434`), LM Studio(`1234`) 우선 연결
- **프로바이더별 RPM 토큰 버킷:** `golang.org/x/time/rate` 기반 요청 속도 제한
- **429 / 5xx 60초 쿨다운:** 한도 초과 프로바이더 즉시 격리 후 다음 순위로 폴백
- **루프백 격리 (`127.0.0.1`):** `local_api_key` 없이 외부 인터페이스(`0.0.0.0`) 바인딩 차단
- **OpenAI 호환 API:** `POST /v1/chat/completions`, `GET /v1/models`, `GET /swagger`

## 디렉토리 구조
```text
safe-router/
├── main.go
├── go.mod / Makefile
├── cmd/               # Cobra CLI 명령 (chat, scan, setup, providers, models, history, export, config, server, version)
└── internal/
    ├── models/        # 내부 DTO & OpenAI 호환 DTO
    ├── config/        # ~/.config/saferouter/config.yaml + ValidateBindAddress
    ├── context/       # SQLite 저장소 및 슬라이딩 윈도우
    ├── provider/      # LocalLLM(Ollama/LM Studio), RateLimitedProvider, API 클라이언트, Rotator
    └── server/        # Bearer 인증 미들웨어, OpenAI 호환 엔드포인트, Swagger UI
```

## 빠른 시작 (Go 1.22+ 필요)
1. **API 키 설정:** 루트의 [keys.conf.example](file:///D:/labs/free-lab/keys.conf.example)을 `D:\labs\free-lab\keys.conf`로 복사하고 사용할 키만 입력합니다. (우선순위: OS 환경변수 > `keys.conf` > `~/.config/saferouter/config.yaml`)
2. **빌드 & 실행:**
```powershell
cd D:\labs\free-lab\safe-router
go mod tidy
go test -v ./...
go build -o saferouter.exe .
.\saferouter.exe scan
.\saferouter.exe server
```
