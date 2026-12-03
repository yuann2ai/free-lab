# Free-Lab: 무료 LLM · 로컬 AI 게이트웨이 & 비동기 파이프라인 실습실

`Free-Lab`은 구독형 AI CLI, 무료 티어 개발자 API, 로컬 LLM(Ollama / LM Studio), 그리고 2단계 비동기 출력 파이프라인을 **목적과 정책(ToS) 경계선별로 비교·실험·운영**하기 위해 구성된 통합 랩입니다.

---

## 한눈에 보는 모듈 비교

| 모듈 | 언어/스택 | 핵심 목적 | ToS / 리스크 성격 | 위치 |
| :--- | :--- | :--- | :--- | :--- |
| **1. Free-API (`freeapi`)** | Go 1.22+ (Cobra + SQLite) | 로컬 AI CLI(`gemini`, `claude`, `codex`, `copilot`, `opencode`) + 무료 API 자동 폴백/로테이션 | 개인 CLI 래핑 포함 (로컬 전용 권장) | [free-api/](file:///D:/labs/free-lab/free-api/README.md) |
| **2. Safe-Router (`saferouter`)** | Go 1.22+ (Cobra + SQLite + `rate`) | 로컬 LLM(Ollama/LM Studio) + 공식 무료 티어 API만 사용하는 ToS 준수형 OpenAI 호환 게이트웨이 | **ToS 완전 준수** (루프백 격리 + RPM 제한) | [safe-router/](file:///D:/labs/free-lab/safe-router/README.md) |
| **3. Decoupled Pipeline** | Python 3.11 + Node.js | 1단계 로컬 AI 생성(`phase1_runner`)과 2단계 파일 감시·백엔드 동기화(`worker-py` / `worker-node`)를 파일 경계로 완전 분리 | **비동기 디커플링** (유휴 시간대 저속 처리 + 멱등성) | [decoupled-pipeline/](file:///D:/labs/free-lab/decoupled-pipeline/README.md) |

---

## 문서 네비게이션 (`inno-lab` 표준 구조)

| 문서 | 용도 | 바로가기 |
| :--- | :--- | :--- |
| **학습 가이드** | 3개 모듈의 설계 철학, ToS 경계선, 아키텍처 및 단계별 실습 | [LEARNING_GUIDE.md](file:///D:/labs/free-lab/LEARNING_GUIDE.md) |
| **운영 런북** | 설치, 빌드, 실행, 테스트, 트러블슈팅 Playbook | [RUNBOOK.md](file:///D:/labs/free-lab/RUNBOOK.md) |
| **컨텍스트 인계서** | 현재 구현 완료 범위, 마일스톤, 다음 작업 로드맵 | [HANDOFF.md](file:///D:/labs/free-lab/HANDOFF.md) |
| **사실 및 미확인 목록** | 검증 완료 항목 vs 미설치/미검증 환경 요건 | [FACTS_AND_UNKNOWNS.md](file:///D:/labs/free-lab/FACTS_AND_UNKNOWNS.md) |
| **원본 설계 명세서** | 본 랩의 출발점이 된 6개 `.md` 청사진 | [modules.md_origin/](file:///D:/labs/free-lab/modules.md_origin/) |
