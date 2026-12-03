# Free-Lab 운영 & 실습 런북 (RUNBOOK)

각 모듈을 로컬에서 빌드·실행·테스트하기 위한 단계별 Playbook입니다.

---

## Playbook 1. Decoupled Pipeline 실행 & 테스트 (Python + Node.js — 즉시 실행 가능)

### 1.1 의존성 설치
```powershell
# Python 메인 워커 의존성
pip install -r D:\labs\free-lab\decoupled-pipeline\worker-py\requirements.txt

# Node.js 폴백 워커 의존성 (PowerShell 실행 정책 우회를 위해 npm.cmd 사용)
cd D:\labs\free-lab\decoupled-pipeline\worker-node
npm.cmd install
```

### 1.2 단위 테스트 실행
```powershell
cd D:\labs\free-lab
python -m unittest decoupled-pipeline\tests\test_pipeline.py -v
```

### 1.3 로컬 E2E 동기화 실습 (터미널 2~3개)
```powershell
# [터미널 1] 2차 백엔드 테스트 서버 기동 (http://127.0.0.1:8000)
python D:\labs\free-lab\decoupled-pipeline\web_service\server.py

# [터미널 2] 파일 감시 워커 기동 (Python 우선 -> 실패 시 Node.js 자동 전환)
powershell -ExecutionPolicy Bypass -File D:\labs\free-lab\decoupled-pipeline\run_worker.ps1

# [터미널 3] 테스트용 결과물 파일 생성하여 동기화 확인
'{"date":"2026-12-03","highlights":["test ok"]}' | Out-File -Encoding utf8 D:\labs\free-lab\decoupled-pipeline\outputs\test_item.json
```
- 확인: `http://127.0.0.1:8000/api/v1/items` 조회 시 `test_item.json` 적재 확인, `decoupled-pipeline/state/processed.json`에 SHA-256 해시 기록 확인.

---

## Playbook 2. Free-API (`freeapi`) 빌드 & 실행 (Go 1.22+ 필요)

### 2.1 공용 API 키 설정 (`keys.conf` 방식 - 권장)
PowerShell 환경변수 스크립트를 매번 실행할 필요 없이, 루트의 [keys.conf.example](file:///D:/labs/free-lab/keys.conf.example)을 `keys.conf`로 복사해서 키만 입력하면 `freeapi.exe`와 `saferouter.exe`가 자동으로 읽어갑니다.

```powershell
Copy-Item D:\labs\free-lab\keys.conf.example D:\labs\free-lab\keys.conf
# 이후 D:\labs\free-lab\keys.conf 파일을 열어 사용할 API 키만 입력
```
- 탐색 순서: `FREE_LAB_KEYS_CONF` 환경변수 → `./keys.conf` → `../keys.conf` → `~/.config/free-lab/keys.conf` (적용 우선순위: OS 환경변수 > `keys.conf` > `config.yaml`)
- `keys.conf`는 `.gitignore`에 포함되어 있어 Git에 올라가지 않습니다.

### 2.2 원클릭 실행 (`.bat` - 가장 추천)
탐색기에서 아래 배치 파일을 더블클릭하면 서버가 바로 켜집니다:
- [start_freeapi_server.bat](file:///D:/labs/free-lab/start_freeapi_server.bat) (`http://127.0.0.1:8080`, Swagger UI: `/swagger`)
- [start_saferouter_server.bat](file:///D:/labs/free-lab/start_saferouter_server.bat) (`http://127.0.0.1:8080`)

### 2.3 수동 빌드 및 실행
```powershell
cd D:\labs\free-lab\free-api
go mod tidy
go test -v ./...
go build -o freeapi.exe .

# 사용 가능한 CLI/API 스캔
.\freeapi.exe scan

# 등록된 API 키 실제 응답 테스트
.\freeapi.exe providers test

# 대화형 설정 마법사 (config.yaml 직접 저장용)
.\freeapi.exe setup

# 단발성 질문 / 파이프 입력
.\freeapi.exe "Go에서 context.WithTimeout 사용법 요약해줘"
git diff | .\freeapi.exe chat "이 변경사항 리뷰해줘"

# 로컬 HTTP 게이트웨이 + Swagger UI (http://127.0.0.1:8080/swagger)
.\freeapi.exe server
```

---

## Playbook 3. Safe-Router (`saferouter`) 빌드 & 실행 (Go 1.22+ 필요)

```powershell
cd D:\labs\free-lab\safe-router
go mod tidy
go test -v ./...
go build -o saferouter.exe .

# Ollama(11434) / LM Studio(1234) 및 공식 API 키 점검
.\saferouter.exe scan

# OpenAI 호환 로컬 게이트웨이 기동 (http://127.0.0.1:8080/v1/chat/completions)
.\saferouter.exe server
```

---

## Playbook 4. 자주 겪는 문제 해결 (Troubleshooting)

1. **PowerShell에서 `npm` 실행 시 `running scripts is disabled` 오류:**
   - `npm` 대신 `npm.cmd`를 사용하세요.
2. **Windows에서 `phase1_runner` 타임존 오류:**
   - `runner.py`에 Windows용 `get_timezone()` 폴백이 포함되어 있어 `tzdata` 없이도 `Asia/Seoul`(UTC+9)로 정상 동작합니다.
3. **`go` 명령어를 찾을 수 없음:**
   - Go 1.22 이상을 설치한 뒤 터미널을 재시작해 `go version`을 확인하세요.
