# 2-Stage Decoupled Output Pipeline (`decoupled-pipeline`)

로컬 AI CLI 실행(트랜잭션 1)과 결과물 백엔드 동기화(트랜잭션 2)를 파일 시스템(`outputs/`) 경계로 완전히 분리하고, **Python(Primary) + Node.js(Fallback)** 이중화 워커로 멱등하게 동기화하는 파이프라인입니다.

- 원본 설계서: [worker_spec.UPDATED.md](file:///D:/labs/free-lab/modules.md_origin/worker_spec.UPDATED.md), [claude_pro_2nd_tz.md](file:///D:/labs/free-lab/modules.md_origin/claude_pro_2nd_tz.md)

## 디렉토리 구조
```text
decoupled-pipeline/
├── phase1_runner/     # Off-Peak 스케줄러 + PID 락 + Rate Limit/Jitter 순차 실행기 (runner.py)
├── outputs/           # [경계] 트랜잭션 1 산출물 (.json, .md) / failed/ (격리)
├── archive/           # 전송 완료 파일 보관 (ARCHIVE_AFTER_SEND=true 시)
├── state/             # processed.json (SHA-256 멱등성), rate_state.json (호출 윈도우/쿨다운)
├── worker-py/         # [Primary] Python watchdog + pydantic 워커 (main.py)
├── worker-node/       # [Fallback] Node.js chokidar + axios 워커 (index.js)
├── web_service/       # 2차 백엔드 테스트용 HTTP 서버 (POST /api/v1/ingest, GET /api/v1/items)
├── tests/             # 단위 테스트 (test_pipeline.py)
├── run_worker.sh      # Linux/macOS용 자동 페일오버 런처
└── run_worker.ps1     # Windows PowerShell용 자동 페일오버 런처
```

## 빠른 시작
```powershell
# 1. 단위 테스트
python -m unittest D:\labs\free-lab\decoupled-pipeline\tests\test_pipeline.py -v

# 2. 워커 의존성 설치
pip install -r D:\labs\free-lab\decoupled-pipeline\worker-py\requirements.txt
cd D:\labs\free-lab\decoupled-pipeline\worker-node; npm.cmd install

# 3. 2차 백엔드 테스트 서버 & 워커 실행
python D:\labs\free-lab\decoupled-pipeline\web_service\server.py
powershell -ExecutionPolicy Bypass -File D:\labs\free-lab\decoupled-pipeline\run_worker.ps1
```
