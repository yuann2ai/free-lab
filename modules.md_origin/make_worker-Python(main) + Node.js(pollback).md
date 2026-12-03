Antigravity 등 AI 코딩 에이전트에게 그대로 던져서 구현을 지시할 수 있도록, Python(메인 워커) + Node.js(폴백/경량 워커) 이중화 아키텍처 스펙으로 정리했습니다.

1. 아키텍처 요약: Python(메인) + Node.js(폴백) 전략
Python (Primary Worker): 파일 감시(watchdog), JSON/Markdown 파싱, SQLite/API 전송, 데이터 전처리 및 검증에 강점이 있어 메인 워커로 적합합니다.

Node.js (Fallback Worker): Python 런타임 환경 오류, 패키지 충돌, 혹은 비동기 I/O 이벤트 처리가 가벼워야 할 때 즉시 대체 실행할 수 있는 폴백(Fallback) 워커로 구성합니다.

공통 규약 (Contract): 두 워커 모두 동일한 감시 디렉토리(./outputs), 상태 관리 DB/로그(processed_files.json 또는 SQLite), 2차 백엔드 Webhook/API 엔드포인트를 공유하여, 어느 쪽이 실행되더라도 중복 처리나 누락 없이 멱등성(Idempotency)을 보장합니다.

2. 에이전트 투입용 마크다운 설계 명세서 (worker_spec.md)
아래 내용을 복사해 .md 파일로 저장한 뒤 Antigravity 에이전트에게 전달하시면 됩니다.

Markdown
# 2-Stage Decoupled Output Pipeline Specification (Python Primary + Node.js Fallback)

## 1. 프로젝트 개요 및 설계 원칙
본 시스템은 로컬 AI CLI(트랜잭션 1)가 생성한 정적 결과물 파일을 감지하여, 2차 백엔드 서버(트랜잭션 2)로 안전하게 동기화하는 로컬 파일 감시(File Watcher) 파이프라인이다.

* **핵심 원칙 (Decoupling):** AI 호출(트랜잭션 1)과 결과물 배포(트랜잭션 2)를 파일 시스템 경계로 완전히 분리한다. 워커는 AI 세션을 직접 호출하지 않으며, 오직 로컬 디렉토리에 생성·수정된 결과물 파일만 감지하여 처리한다.
* **이중화 전략 (Primary & Fallback):**
  * **Primary (Python):** 데이터 검증, 파싱, 재시도 로직을 포함한 메인 워커.
  * **Fallback (Node.js):** Python 프로세스 비정상 종료, 환경 의존성 문제, 또는 경량 실행이 필요할 때 즉시 투입 가능한 동일 스펙의 대체 워커.
* **멱등성 보장 (Idempotency):** 파일 해시(SHA-256) 및 처리 상태 로그를 공유하여, 메인과 폴백 워커가 교차 실행되더라도 동일한 파일이 중복 전송되지 않도록 제어한다.

---

## 2. 디렉토리 구조 (권장)
```text
project-root/
├── outputs/                  # [감시 대상] 트랜잭션 1 결과물 저장소 (.json, .md)
├── archive/                  # [처리 완료] 전송 성공한 파일 이동 또는 백업
├── state/
│   └── processed.json        # 처리 완료된 파일명 및 SHA-256 해시 기록 (공통 상태 저장소)
├── worker-py/                # [Primary] Python 메인 워커
│   ├── main.py
│   ├── requirements.txt      # watchdog, requests, pydantic
│   └── .env
├── worker-node/              # [Fallback] Node.js 폴백 워커
│   ├── index.js
│   ├── package.json          # chokidar, axios, dotenv
│   └── .env
└── run_worker.sh             # Python 실행 실패 시 Node.js로 자동 전환하는 헬스체크 스크립트
3. 공통 동작 파이프라인 (트랜잭션 2 상세)
두 워커(Python / Node.js)는 언어만 다를 뿐 아래의 동일한 5단계 파이프라인을 수행해야 한다.

파일 이벤트 감지 (File Detection):

대상 경로: ./outputs 내의 .json, .md 파일 (created, modified 이벤트).

임시 파일 필터링: .tmp, .swp, ~ 등으로 시작하거나 끝나는 에디터/CLI 작성 중인 임시 파일은 무시한다.

쓰기 완료 대기 (Debounce & Stability Check):

CLI가 스트리밍으로 파일을 쓰는 도중 읽는 것을 방지하기 위해, 마지막 수정 시간(mtime) 기준 1.5초~2초간 파일 크기 변화가 없을 때 처리를 시작한다.

중복 및 무결성 검증 (Validation & Deduplication):

파일의 SHA-256 해시를 계산해 state/processed.json과 대조한다. 이미 처리된 해시와 동일하면 스킵한다.

.json 파일의 경우 유효한 JSON 문법인지 파싱 검증을 수행한다.

2차 백엔드 전송 (Payload Dispatch):

검증된 데이터(파일명, 해시, 생성 시각, 본문 텍스트/JSON)를 2차 백엔드 API(POST /api/v1/ingest)로 전송한다.

네트워크 일시 오류(5xx, Timeout) 시 Exponential Backoff(1초 → 2초 → 4초, 최대 3회)로 재시도한다.

상태 기록 및 정리 (Commit & Cleanup):

HTTP 200/201 응답 수신 시 state/processed.json에 파일명, 해시, 처리 시각을 기록한다.

설정 옵션(ARCHIVE_AFTER_SEND=true)에 따라 원본 파일을 ./archive로 이동하거나 유지한다.

4. 워커별 기술 스택 및 구현 요구사항
A. Primary Worker: Python (worker-py)
라이브러리: watchdog (파일 시스템 이벤트), requests 또는 httpx (HTTP 클라이언트), pydantic (페이로드 스키마 검증), python-dotenv (환경변수).

역할: 평시 상시 구동되는 메인 데몬. 복잡한 텍스트 정제나 마크다운 메타데이터(Frontmatter) 추출 로직이 추가될 경우 Python 쪽을 우선 확장한다.

B. Fallback Worker: Node.js (worker-node)
라이브러리: chokidar (파일 감시 및 awaitWriteFinish 내장 옵션 활용), axios 또는 내장 fetch, dotenv.

역할: Python 가상환경 깨짐, 런타임 에러, 혹은 백그라운드 상주 리소스를 최소화해야 할 때 사용하는 폴백 엔진.

특이사항: chokidar의 awaitWriteFinish 옵션을 활성화하여 쓰기 완료 대기 로직을 간결하게 구현한다.

C. 자동 페일오버 런처 (run_worker.sh / 프로세스 매니저)
Python 워커(worker-py/main.py)를 먼저 실행한다.

Python 프로세스가 비정상 종료(Exit Code != 0)되거나 환경 오류로 시작에 실패할 경우, 즉시 알림 로그를 남기고 Node.js 워커(worker-node/index.js)를 폴백으로 실행한다.

5. 공통 환경변수 스펙 (.env.example)
코드 스니펫
WATCH_DIR=../outputs
ARCHIVE_DIR=../archive
STATE_FILE=../state/processed.json
BACKEND_ENDPOINT=http://localhost:8000/api/v1/ingest
BACKEND_API_KEY=your_internal_secret_key
DEBOUNCE_SECONDS=2.0
MAX_RETRIES=3
ARCHIVE_AFTER_SEND=false
6. 에이전트 구현 지시사항 (Prompt Guide)
위 명세서를 바탕으로 worker-py와 worker-node 두 디렉토리에 각각 독립 실행 가능한 워커 코드를 작성하라. 두 워커는 동일한 state/processed.json 포맷과 BACKEND_ENDPOINT 페이로드 규격을 준수해야 하며, run_worker.sh를 통해 Python 우선 실행 및 실패 시 Node.js 폴백 전환이 동작하도록 구성하라.


---

### 요약: 이 구조의 장점
1. **역할 분담 명확화:** 평소에는 데이터 가공이 편한 **Python**이 메인으로 돌고, Python 환경이 꼬이거나 가볍게 돌려야 할 때는 **Node.js**가 상태 파일(`processed.json`)을 그대로 이어받아 바통을 터치합니다.
2. **에이전트 친화적 명세:** Antigravity 에이전트에게 위 마크다운 문서만 넘기면 파일 구조, 라이브러리, 예외 처리(Debounc