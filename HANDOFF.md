# Free-Lab 프로젝트 컨텍스트 인계서 (HANDOFF)

> **문서 목적:** 새 대화 세션에서도 맥락 손실 없이 바로 검증·확장 작업을 이어갈 수 있도록 현재 구현 상태, 검증 결과, 다음 단계를 정리한 인계 문서입니다.

---

## 1. 기본 작업 정보
- **로컬 작업 경로:** `D:\labs\free-lab`
- **원본 명세 위치:** `D:\labs\free-lab\modules.md_origin\` (6개 `.md` 파일)
- **마지막 업데이트:** 2026-12-03

---

## 2. 모듈별 구현 현황 (Milestones)

| 모듈 | 구현 상태 | 검증 상태 | 비고 |
| :--- | :---: | :---: | :--- |
| **1. `free-api/`** | **100% 소스 구현 완료** | 미빌드 (로컬 Go 미설치) | `cmd/`, `internal/`, `rotator_test.go`, `Makefile` 완료 |
| **2. `safe-router/`** | **100% 소스 구현 완료** | 미빌드 (로컬 Go 미설치) | `local_llm.go`, `rate.Limiter`, `auth.go`, `rotator_test.go` 완료 |
| **3. `decoupled-pipeline/`** | **100% 구현 완료** | **단위 테스트·문법 검증 통과** | `runner.py` Windows `ZoneInfo` 폴백 수정 반영, `unittest` 3/3 OK |
| **4. 랩 문서화 (`inno-lab` 표준)** | **완료** | - | 루트/모듈별 `README.md`, `LEARNING_GUIDE.md`, `RUNBOOK.md`, `FACTS_AND_UNKNOWNS.md` |

---

## 3. 새 대화 시작 시 1초 프롬프트
```text
D:\labs\free-lab\HANDOFF.md와 FACTS_AND_UNKNOWNS.md 읽고 다음 미검증 항목부터 진행해줘.
```

---

## 4. 다음 작업 로드맵
1. Go 1.22+ 설치 후 `free-api`와 `safe-router`의 `go mod tidy && go test ./...` 및 바이너리 빌드 검증.
2. `decoupled-pipeline` 외부 패키지(`requirements.txt`, `npm.cmd install`) 설치 후 `web_service` + `worker-py` / `worker-node` E2E 연동 테스트 수행.
3. 필요 시 `free-api` / `safe-router` 실행용 `.bat` 원클릭 런처 추가.
