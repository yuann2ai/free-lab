지금 바로 쓰는 2가지 방법
1) 터미널에서 바로 프롬프팅하기 (가장 간단)
powershell
# 한 줄 질문
D:\labs\free-lab\free-api\freeapi.exe "Ego lite Vercel 배포 체크리스트 5줄로 정리해줘"
# 계속 이어서 대화하고 싶을 때 (REPL 모드)
D:\labs\free-lab\free-api\freeapi.exe

내부적으로 claude-cli를 자동으로 호출하고, 실패하면 다음 엔진(copilot-cli 등)으로 자동 폴백합니다.

2) 내가 만드는 프로젝트(frist_pjt 등) 코드에서 API처럼 호출하기
터미널 1개를 켜서 게이트웨이 서버를 띄워둡니다:
powershell
D:\labs\free-lab\free-api\freeapi.exe server
내 코드에서 Anthropic/OpenAI 유료 키 대신 http://127.0.0.1:8080/freeapi/chat만 호출합니다:
Python 예시:
python
import requests
res = requests.post(
    "http://127.0.0.1:8080/freeapi/chat",
    json={"message": "여기에 프롬프트 입력"}
)
print(res.json()["response"])
JavaScript / Node.js 예시:
javascript
const res = await fetch("http://127.0.0.1:8080/freeapi/chat", {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ message: "여기에 프롬프트 입력" }),
});
const data = await res.json();
console.log(data.response);
혹시 스크린샷의 앱(Claude Desktop / OpenAI 호환 앱)에 직접 붙이려는 거라면?
지금 freeapi는 /freeapi/chat 주소만 열려 있습니다.
만약 외부 앱이나 툴이 OpenAI 표준 규격(http://127.0.0.1:8080/v1/chat/completions)을 요구한다면:
safe-router + 로컬 Ollama(완전 무료)를 쓰거나,
free-api에 /v1/chat/completions OpenAI 호환 경로도 같이 열어드릴 수 있습니다. (원하시면 말씀해 주세요!)


, 맞습니다! 지금 켜두신 http://127.0.0.1:8080이 바로 로컬 AI 게이트웨이입니다.

내 프로그램이나 스크립트들이 각각 claude, copilot, 무료 API 키를 따로 신경 쓸 필요 없이 http://127.0.0.1:8080 한 곳으로만 요청을 보내면, 뒤에서 게이트웨이(freeapi.exe server)가 사용 가능한 엔진(claude-cli → copilot-cli → 무료 API)으로 자동 라우팅해 줍니다.

다만 어디에서 이 게이트웨이를 호출하느냐에 따라 2가지만 구분하시면 됩니다:

내 코드 / 스크립트 / 웹 백엔드에서 호출할 때:
지금 바로 가능! (POST http://127.0.0.1:8080/freeapi/chat)
외부 AI 앱(Cursor, Continue, Cline, Open WebUI, openai SDK 등)에서 http://127.0.0.1:8080/v1 게이트웨이로 붙일 때:
외부 앱들은 대부분 OpenAI 표준 경로(/v1/chat/completions, /v1/models)를 찾습니다.
원하시면 free-api에도 /v1/chat/completions와 /v1/models를 추가해서 범용 OpenAI 호환 게이트웨이로도 바로 붙일 수 있게 해드릴까요?

(참고: 아까 스크린샷 왼쪽 아래 omen_yuann · Gateway 표시는 Claude Desktop 앱 자체의 연결 상태이고, 127.0.0.1:8080과는 별개입니다.)