# 2-Stage Decoupled Output Pipeline Specification (Python Primary + Node.js Fallback)

## 1. 프로젝트 개요 및 설계 원칙

본 시스템은 로컬 AI CLI(트랜잭션 1)가 유휴 시간대에 생성한 정적 결과물 파일을 감지하여, 2차 백엔드 서버(트랜잭션 2)로 안전하게 동기화하는 로컬 파일 감시(File Watcher) 파이프라인이다.

* **핵심 원칙 (Decoupling):** AI 호출(트랜잭션 1)과 결과물 배포(트랜잭션 2)를 파일 시스템 경계로 완전히 분리한다. 워커는 AI 세션을 직접 호출하지 않으며, 오직 로컬 디렉토리에 생성·수정된 결과물 파일만 감지하여 처리한다.
* **유휴 자원 회수 전략 (Off-Peak Utilization):** 사람이 직접 대화형으로 집중 작업하는 주간 시간대에는 백그라운드 자동화를 억제하고, 수면·휴식 등 **유휴 시간대(Off-Peak Hours)**에만 저속(Low-Rate)으로 큐를 소화하여 5시간 단위 세션 한도 충돌을 방지한다.
* **이중화 전략 (Primary & Fallback):**
  * **Primary (Python):** 데이터 검증, 파싱, 재시도 로직을 포함한 메인 워커.
  * **Fallback (Node.js):** Python 프로세스 비정상 종료, 환경 의존성 문제, 또는 경량 실행이 필요할 때 즉시 투입 가능한 동일 스펙의 대체 워커.
* **멱등성 보장 (Idempotency):** 파일 해시(SHA-256) 및 처리 상태 로그를 공유하여, 메인과 폴백 워커가 교차 실행되더라도 동일한 파일이 중복 전송되지 않도록 제어한다.

---

## 2. 디렉토리 구조 (권장)

```text
project-root/
├── phase1_runner/            # [트랜잭션 1] 유휴 시간 스케줄링 및 요청 간격 제어 래퍼
│   ├── queue/                # 실행 대기 작업 명세 (.task.json)
│   └── runner.py             # Off-Peak 스케줄러 + Rate Limiting + Jitter 순차 실행기
├── outputs/                  # [경계/감시 대상] 트랜잭션 1 결과물 저장소 (.json, .md)
├── archive/                  # [처리 완료] 전송 성공한 파일 이동 또는 백업
├── state/
│   ├── processed.json        # 처리 완료된 파일명 및 SHA-256 해시 기록
│   └── rate_state.json       # 트랜잭션 1 최근 호출 시각, 윈도우 카운트, 쿨다운 상태 기록
├── worker-py/                # [Primary] Python 메인 워커
│   ├── main.py
│   ├── requirements.txt      # watchdog, requests, pydantic, python-dotenv
│   └── .env
├── worker-node/              # [Fallback] Node.js 폴백 워커
│   ├── index.js
│   ├── package.json          # chokidar, axios, dotenv
│   └── .env
└── run_worker.sh             # Python 실행 실패 시 Node.js로 자동 전환하는 헬스체크 스크립트
```

---

## 3. 트랜잭션 1 안전성 및 유휴 시간 스케줄링 규칙

로컬 환경에서 버려지는 유휴 구독 자원을 회수하되, 사용자의 직접 작업 방해 및 비정상적 기계 폭주(Burst) 탐지를 피하기 위해 `phase1_runner`는 아래의 규칙을 강제해야 한다.

### A. 유휴 시간대 스케줄링 (Off-Peak Active Window)

1. **허용 시간대 제한 (Active Window):**
   * 환경변수 `ACTIVE_HOURS`로 지정된 유휴 시간대(예: 새벽 `01:00~07:00` 및 점심/휴식 `12:00~13:30`)에만 큐 처리를 활성화한다.
   * 자정을 넘어가는 시간 범위(예: `23:00~06:00`)도 정확히 판별할 수 있도록 로컬 타임존(`Asia/Seoul`) 기준 분(Minute) 단위 환산 비교 로직을 사용한다.
2. **활성 시간대 진입·종료 시 랜덤 오프셋 (Start/Stop Jitter):**
   * 매일 정확히 `01:00:00`에 첫 호출이 시작되는 기계적 패턴을 피하기 위해, 시작 시각에 `0 ~ 15분` 사이의 무작위 지연(`START_JITTER_MINUTES`)을 적용한다.
   * 종료 시간대(예: `07:00`)가 도래하면 현재 실행 중인 1건의 작업만 마무리한 뒤 즉시 대기(Standby) 모드로 전환하여 주간 직접 사용 세션을 보존한다.
3. **사용자 활성 감지 양보 (User Activity Yield - 선택 권장):**
   * 최근 `USER_IDLE_MINUTES`(예: `30분`) 이내에 사용자가 직접 `claude` CLI 세션을 실행한 흔적(프로세스 또는 최근 히스토리 수정 시각)이 감지되면, 유휴 시간대라도 백그라운드 실행을 일시 양보한다.

### B. 요청 간격 제어 (Rate Limiting & Jitter)

1. **단일 동시성 강제 (Strict Concurrency = 1):**
   * 프로세스 락(File Lock 또는 PID Lock)을 사용하여 로컬 CLI 프로세스가 동시에 2개 이상 병렬 실행되는 것을 원천 차단한다.
2. **최소 호출 간격 및 랜덤 지터 (Min Interval + Random Jitter):**
   * 이전 호출 완료 시점으로부터 최소 `MIN_INTERVAL_SECONDS` (권장: `90초 ~ 180초`) 이상 경과해야 다음 작업을 실행한다.
   * 최소 간격에 무작위 지연 시간(Jitter, 예: `0 ~ 60초` 랜덤 추가)을 더해 저속 분산 처리한다.
3. **슬라이딩 윈도우 한도 제어 (Sliding Window Cap):**
   * `state/rate_state.json`에 타임스탬프를 기록하여 최근 1시간 내 최대 호출 횟수(`MAX_CALLS_PER_HOUR`, 권장: `10~15회`)를 초과할 경우 다음 윈도우가 열릴 때까지 대기한다.
4. **세션 한도 도달 감지 및 쿨다운 (Session Limit Cooldown):**
   * CLI 표준 출력(stdout/stderr)에서 한도 초과(Rate limit / Usage limit) 메시지가 감지되면 즉시 재시도를 중단하고, 지정된 쿨다운 시간(`COOLDOWN_MINUTES`, 권장: `60분`) 동안 대기 상태로 전환한다.

---

## 4. 트랜잭션 2 공통 파이프라인 및 백오프 재시도 규칙

트랜잭션 2(파일 감시 워커)는 시간대 제한 없이 24시간 상시 대기하며, `./outputs`에 새 결과물이 떨어지는 즉시 2차 백엔드로 동기화한다.

### A. 5단계 처리 파이프라인

1. **파일 이벤트 감지 (File Detection):**
   * 대상 경로: `./outputs` 내의 `.json`, `.md` 파일 (`created`, `modified` 이벤트).
   * 임시 파일 필터링: `.tmp`, `.swp`, `~` 등으로 시작하거나 끝나는 에디터/CLI 작성 중인 임시 파일은 무시한다.
2. **쓰기 완료 대기 (Debounce & Stability Check):**
   * CLI가 스트리밍으로 파일을 쓰는 도중 읽는 것을 방지하기 위해, 마지막 수정 시간(`mtime`) 기준 **1.5초\~2초간 파일 크기 변화가 없을 때** 처리를 시작한다.
3. **중복 및 무결성 검증 (Validation & Deduplication):**
   * 파일의 `SHA-256` 해시를 계산해 `state/processed.json`과 대조한다. 이미 처리된 해시와 동일하면 스킵한다.
   * `.json` 파일의 경우 유효한 JSON 문법인지 파싱 검증을 수행한다.
4. **2차 백엔드 전송 (Payload Dispatch):**
   * 검증된 데이터(파일명, 해시, 생성 시각, 본문 텍스트/JSON)를 2차 백엔드 API(`POST /api/v1/ingest`)로 전송한다.
5. **상태 기록 및 정리 (Commit & Cleanup):**
   * HTTP 200/201 응답 수신 시 `state/processed.json`에 파일명, 해시, 처리 시각을 기록한다.
   * 설정 옵션(`ARCHIVE_AFTER_SEND=true`)에 따라 원본 파일을 `./archive`로 이동하거나 유지한다.

### B. 2차 백엔드 전송 지수 백오프 재시도 규칙 (Exponential Backoff with Jitter)

2차 백엔드 서버가 일시적으로 응답하지 않거나 부하가 걸렸을 때 워커가 죽거나 데이터를 유실하지 않도록 아래 재시도 정책을 적용한다.

* **재시도 대상 오류 (Retryable Errors):**
  * 네트워크 연결 오류 (`ConnectionError`, `ETIMEDOUT`, `ECONNRESET`)
  * HTTP 상태 코드 `408` (Request Timeout), `429` (Too Many Requests), `500`, `502`, `503`, `504`
* **즉시 실패 처리 오류 (Non-Retryable Errors):**
  * HTTP 상태 코드 `400` (Bad Request), `401` (Unauthorized), `403` (Forbidden), `422` (Unprocessable Entity) — 페이로드 포맷이나 인증키 문제이므로 재시도하지 않고 에러 로그(`failed_ingest.log`)에 기록 후 스킵한다.
* **대기 시간 계산 공식:**

  $$\text{Delay} = \min\left(\text{BASE\_DELAY} \times 2^{\text{attempt}} + \text{random}(0, 1.0),\ \text{MAX\_DELAY}\right)$$

  * `BASE_DELAY`: `2.0초`
  * `MAX_RETRIES`: `4회` (최초 시도 포함 총 5회)
  * `MAX_DELAY`: `30.0초`
  * 예시 대기 흐름: `1차 실패 후 약 2.3초` $\rightarrow$ `2차 실패 후 약 4.7초` $\rightarrow$ `3차 실패 후 약 8.2초` $\rightarrow$ `4차 실패 후 약 16.5초`
* **최종 실패 시 처리 (Dead Letter Handling):**
  * 최대 재시도 횟수를 모두 소진하면 해당 파일을 `./outputs/failed/` 디렉토리로 격리하고, 동일 파일이 무한 루프에 빠지지 않도록 에러 상태 코드와 함께 기록한다.

---

## 5. 워커별 기술 스택 및 페일오버 구조

### A. Primary Worker: Python (`worker-py`)
* **라이브러리:** `watchdog` (파일 시스템 이벤트), `httpx` 또는 `requests` (HTTP 클라이언트), `pydantic` (페이로드 스키마 검증), `python-dotenv` (환경변수).
* **역할:** 평시 상시 구동되는 메인 데몬. 마크다운 Frontmatter 추출이나 복잡한 JSON 스키마 변환 로직을 담당한다.

### B. Fallback Worker: Node.js (`worker-node`)
* **라이브러리:** `chokidar` (파일 감시 및 `awaitWriteFinish` 내장 옵션 활용), `axios` 또는 내장 `fetch`, `dotenv`.
* **역할:** Python 가상환경 오류, 패키지 충돌, 혹은 런타임 크래시 발생 시 즉시 대체 투입되는 경량 폴백 엔진.

### C. 자동 페일오버 런처 (`run_worker.sh`)
* Python 워커(`worker-py/main.py`)를 우선 실행한다.
* Python 프로세스가 비정상 종료(`Exit Code != 0`)될 경우 3초 대기 후 재시도를 1회 시도하고, 연속 실패 시 즉시 Node.js 워커(`worker-node/index.js`)로 자동 전환하여 파일 감시 공백을 최소화한다.

---

## 6. 공통 환경변수 스펙 (`.env.example`)

```env
# 디렉토리 및 상태 파일 경로
WATCH_DIR=../outputs
ARCHIVE_DIR=../archive
FAILED_DIR=../outputs/failed
STATE_FILE=../state/processed.json
RATE_STATE_FILE=../state/rate_state.json

# 트랜잭션 1: 유휴 시간대 스케줄링 (Off-Peak Scheduling)
TIMEZONE=Asia/Seoul
ACTIVE_HOURS=01:00-07:00,12:00-13:30
START_JITTER_MINUTES=15
USER_IDLE_MINUTES=30

# 트랜잭션 1: 요청 간격 제어 (Rate Limiting)
MIN_INTERVAL_SECONDS=120
JITTER_MAX_SECONDS=60
MAX_CALLS_PER_HOUR=12
COOLDOWN_MINUTES=60

# 트랜잭션 2: 2차 백엔드 연동 및 재시도 설정
BACKEND_ENDPOINT=http://localhost:8000/api/v1/ingest
BACKEND_API_KEY=your_internal_secret_key
DEBOUNCE_SECONDS=2.0
BASE_DELAY_SECONDS=2.0
MAX_DELAY_SECONDS=30.0
MAX_RETRIES=4
ARCHIVE_AFTER_SEND=false
```

---

## 7. 에이전트 구현 지시사항 (Prompt Guide)

> 위 명세서(`worker_spec.md`)를 바탕으로 다음 세 가지 모듈을 구현하라:
> 1. `phase1_runner/runner.py`: 유휴 시간대(`ACTIVE_HOURS`, 자정 교차 범위 지원, 시작 랜덤 오프셋, 사용자 활성 양보) 내에서만 동작하며, 단일 동시성 락, 최소 간격 + 랜덤 지터, 시간당 호출 제한, 한도 초과 쿨다운이 적용된 저속 순차 작업 실행기.
> 2. `worker-py` 및 `worker-node`: 동일한 `state/processed.json` 해시 검증과 지수 백오프 재시도(4xx 즉시 실패 / 5xx·네트워크 오류 재시도 / 최종 실패 시 `failed/` 격리) 규격을 준수하는 이중화 파일 감시 워커.
> 3. `run_worker.sh`: Python 메인 워커 우선 실행 및 연속 비정상 종료 시 Node.js 폴백 워커로 자동 전환하는 런처 스크립트.