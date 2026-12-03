# Free-Lab 사실 및 미확인 목록 (Facts & Unknowns Ledger)

본 문서는 현재 시점에서 **실제 도구 실행으로 증명된 사실**과 **환경 제약으로 아직 검증되지 않은 항목**을 명확히 구분해 기록합니다.

---

## 1. 확인된 사실 목록 (Verified Facts)

1. **로컬 런타임 환경:**
   - `Python 3.11.9` 및 `Node.js v26.13.1`이 설치되어 있음.
   - Windows PowerShell 실행 정책으로 인해 `npm.ps1`은 차단되며 `npm.cmd`를 사용해야 함.
2. **`decoupled-pipeline/` 검증 결과:**
   - `python -m unittest decoupled-pipeline\tests\test_pipeline.py -v` 실행 결과 3개 테스트(`test_active_window_same_day_and_midnight_crossing`, `test_pid_lock_acquire_and_release`, `test_rate_limit_detection`) **모두 통과 (`OK`)**.
   - Windows Python 기본 환경에 `tzdata` 패키지가 없어 `ZoneInfo("Asia/Seoul")`이 실패하는 것을 확인하고, [runner.py](file:///D:/labs/free-lab/decoupled-pipeline/phase1_runner/runner.py)에 `get_timezone()` 폴백 로직을 적용해 해결함.
   - `python -m py_compile` (`runner.py`, `worker-py/main.py`, `web_service/server.py`) 및 `node --check decoupled-pipeline\worker-node\index.js` 문법 검사 **통과 (exit code 0)**.
3. **소스 파일 생성 완료:**
   - `free-api/`, `safe-router/`, `decoupled-pipeline/`의 모든 설계 명세 기반 소스 파일이 작성됨.

---

## 2. 미확인 / 미검증 항목 (Residual Unknowns)

| 식별자 | 항목 | 현재 상태 | 해소 조건 |
| :---: | :--- | :--- | :--- |
| **UNK-01** | `free-api` Go 컴파일 및 단위 테스트 | 미실행 (`go` 미설치) | Go 1.22+ 설치 후 `cd free-api && go mod tidy && go test ./...` 실행 |
| **UNK-02** | `safe-router` Go 컴파일 및 단위 테스트 | 미실행 (`go` 미설치) | Go 1.22+ 설치 후 `cd safe-router && go mod tidy && go test ./...` 실행 |
| **UNK-03** | `worker-py` / `worker-node` 라이브 E2E 전송 | 미실행 (외부 패키지 미설치) | `pip install -r worker-py/requirements.txt` 및 `npm.cmd install` 후 `web_service/server.py`와 연동 테스트 |
| **UNK-04** | 외부 AI CLI 및 무료 티어 API 실호출 | 미실행 (API 키/로컬 LLM 미연결) | `OLLAMA` 또는 실제 API 키 설정 후 `scan` / `providers test` 실행 |
