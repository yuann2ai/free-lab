# Free-Lab 프로젝트 컨텍스트 인계서 (HANDOFF)

> **문서 목적:** 새 대화 세션이나 메인 세션에서도 맥락 손실 없이 바로 작업을 이어갈 수 있도록 현재 구현 상태, 검증 결과, 다음 단계를 정리한 인계 문서입니다.

---

## 1. 기본 작업 정보
- **로컬 작업 경로:** `D:\labs\free-lab`
- **원격 GitHub 저장소:** `https://github.com/yuann2ai/free-lab` (`main` 브랜치, 초기 커밋 `c2f18db` 푸시 완료)
- **원본 명세 위치:** `D:\labs\free-lab\modules.md_origin\` (6개 `.md` 파일 → 3개 모듈로 통합 구현)
- **마지막 업데이트:** 2026-12-03

---

## 2. 모듈별 구현 및 검증 현황 (Milestones)

| 모듈 | 구현 상태 | 검증 상태 | 비고 |
| :--- | :---: | :---: | :--- |
| **1. `free-api/`** | **100% 완료** | **Go 1.27.4 테스트·빌드·실행 통과** | `claude-cli` + `copilot-cli` 연동 확인, `keys.conf` 지원, `/freeapi/chat` + `/v1/messages` + `/v1/chat/completions` + 한글 Swagger UI + `start_freeapi_server.bat` |
| **2. `safe-router/`** | **100% 완료** | **Go 1.27.4 테스트·빌드 통과** | `local_llm.go`, `rate.Limiter`, `auth.go`, `keys.conf` 지원, 한글 Swagger UI + `start_saferouter_server.bat` |
| **3. `decoupled-pipeline/`** | **100% 완료** | **단위 테스트·문법 검증 통과** | `runner.py` Windows `ZoneInfo` 폴백 반영, `unittest` 3/3 OK, `py_compile` & `node --check` OK |
| **4. 랩 문서화 (`inno-lab` 표준)** | **완료** | - | 루트/모듈별 `README.md`, `LEARNING_GUIDE.md`, `RUNBOOK.md`, `FACTS_AND_UNKNOWNS.md` |

---

## 3. 최근 세션 주요 변경 내역 (서브 대화 통합 기록)
- **Go 1.27.4 설치 및 바이너리 빌드:** `freeapi.exe`, `saferouter.exe` 빌드 및 `go test ./...` 전원 통과.
- **Claude Code CLI 연동:** `C:\Users\omen_yuann\.local\bin\claude.exe` 설치 및 `freeapi.exe chat -p claude-cli` 실응답 확인.
- **공용 키 설정(`keys.conf`) 도입:** [keys.conf.example](file:///D:/labs/free-lab/keys.conf.example) 추가 및 `free-api`, `safe-router` 자동 로드 구현.
- **프로토콜 호환 확장 & 한글 Swagger UI:** `free-api`에 Anthropic 호환(`/v1/messages`, `/v1/messages/count_tokens`) 및 OpenAI 호환(`/v1/chat/completions`, `/v1/models`) 추가, Swagger UI 한글 가이드 적용.
- **원클릭 실행 배치 파일 추가:** [start_freeapi_server.bat](file:///D:/labs/free-lab/start_freeapi_server.bat), [start_saferouter_server.bat](file:///D:/labs/free-lab/start_saferouter_server.bat).

---

## 4. 새 대화 / 메인 대화 복귀 시 1초 프롬프트
```text
D:\labs\free-lab\HANDOFF.md와 FACTS_AND_UNKNOWNS.md 읽고 바로 이어서 진행해줘.
```
