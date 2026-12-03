# Free-Lab 학습 & 아키텍처 마스터 가이드

본 가이드는 `free-lab`의 3개 모듈(`free-api`, `safe-router`, `decoupled-pipeline`)이 **왜 서로 다르게 설계되었는지**, 그리고 각 모듈을 어떤 순서로 이해하고 실습하면 되는지 설명합니다.

---

## 1. 전체 아키텍처와 선택 기준

무료 또는 구독형 AI 자원을 자동화/서비스에 연결할 때는 항상 **편의성**과 **플랫폼 이용약관(ToS) 안전성** 사이의 경계를 이해해야 합니다.

```text
[사용 목적]
  ├── 1) 내 PC 터미널/스크립트에서 CLI와 무료 API를 묶어 쓰고 싶다
  │      └─► Lab 1: free-api (CLI 래퍼 + 무료 API 자동 로테이션)
  │
  ├── 2) IDE·옵시디언·외부 도구에 OpenAI 호환 엔드포인트를 안전하게 붙이고 싶다
  │      └─► Lab 2: safe-router (Ollama/LM Studio + 공식 API 키 + RPM 제한 + 루프백 격리)
  │
  └── 3) 구독형 CLI(Claude Pro 등) 산출물을 가족/팀용 백엔드 DB로 안전하게 넘기고 싶다
         └─► Lab 3: decoupled-pipeline (유휴 시간 스케줄러 + 파일 경계 분리 + 이중화 워커)
```

---

## 2. Lab 1: Free-API (`free-api/`)

### 핵심 개념
- **Zero-Config CLI Wrapping:** `PATH`에 설치된 `gemini`, `claude`, `codex`, `copilot`, `opencode` 바이너리를 자동 탐지해 비대화형 플래그(`--yolo`, `--print`, `exec --full-auto` 등)로 실행합니다.
- **Auto-Rotation (`Rotator`):** 1순위 CLI가 실패하거나 한도 초과/타임아웃이 나면, 다음 CLI 또는 무료 티어 HTTP API(Gemini, Groq, Cerebras, Mistral, OpenRouter, Cohere, GitHub Models, Cloudflare)로 자동 폴백합니다.
- **상태 유지 (SQLite):** `~/.local/share/freeapi/conversations.db`에 대화 이력을 저장하고 슬라이딩 윈도우로 CLI용 프롬프트/API용 메시지 배열을 각각 조립합니다.

---

## 3. Lab 2: Safe-Router (`safe-router/`)

### 핵심 개념 (ToS 준수 가드레일)
- **구독형 CLI/OAuth 스크래핑 배제:** 소비자 구독 세션을 HTTP 서버로 프록시하지 않습니다.
- **로컬 추론 우선 (`TierLocal` → `TierFreeAPI`):** `127.0.0.1:11434`(Ollama)와 `127.0.0.1:1234`(LM Studio)를 먼저 탐색(500ms 타임아웃)한 뒤, 없을 때만 공식 개발자 API 키를 사용합니다.
- **RPM 토큰 버킷 + 60초 쿨다운:** `golang.org/x/time/rate`로 프로바이더별 분당 요청 수(RPM)를 제한하고, `HTTP 429`/`5xx` 발생 시 60초 쿨다운에 넣어 지연 낭비를 막습니다.
- **루프백 격리:** `127.0.0.1` 외의 호스트로 바인딩하려 할 경우 `server.local_api_key`가 없으면 서버 기동을 거부합니다.
- **OpenAI 호환 API:** `/v1/chat/completions`, `/v1/models`를 제공해 기존 OpenAI 클라이언트에서 URL만 바꿔 바로 연결할 수 있습니다.

---

## 4. Lab 3: 2-Stage Decoupled Output Pipeline (`decoupled-pipeline/`)

### 핵심 개념 (2단계 물리적 분리)
```text
[Phase 1: 로컬 생성 (트랜잭션 1)]       [파일 시스템 경계]        [Phase 2: 비동기 동기화 (트랜잭션 2)]
  phase1_runner/runner.py  ──────────►  outputs/*.json, *.md  ──►  worker-py/main.py (Primary)
  • Off-Peak 시간대만 동작                                           └─ 실패 시 worker-node/index.js (Fallback)
  • PID 락 (동시성=1)                                               • Debounce (쓰기 완료 대기)
  • 최소 간격 + 랜덤 지터                                            • SHA-256 멱등성 체크 (state/processed.json)
  • 시간당 호출 캡 + 쿨다운                                          • 지수 백오프 재시도 / failed 격리
                                                                         │
                                                                         ▼
                                                               web_service/server.py (POST /api/v1/ingest)
```

- **역방향 호출 금지:** 2차 백엔드(`web_service`)에서 Phase 1(`phase1_runner`)을 직접 트리거하지 않습니다.
- **이중화 워커:** Python(`watchdog`)이 메인으로 동작하고, 연속 실패 시 `run_worker.sh` / `run_worker.ps1`이 Node.js(`chokidar`) 폴백 워커로 자동 전환합니다. 두 워커가 `state/processed.json`을 공유하므로 중복 전송이 발생하지 않습니다.
