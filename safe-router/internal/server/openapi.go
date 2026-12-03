package server

const OpenAPISpecJSON = `{
  "openapi": "3.0.3",
  "info": {
    "title": "Safe-Router OpenAI 호환 로컬 게이트웨이",
    "version": "1.0.0",
    "description": "약관(ToS)을 준수하여 로컬 LLM(Ollama, LM Studio)과 공식 무료 티어 API만 라우팅하는 OpenAI 호환 게이트웨이입니다.\n\n**사용 방법 (3단계):**\n1. 아래 **POST /v1/chat/completions** 항목을 클릭해 펼칩니다.\n2. 오른쪽 **Try it out** 버튼을 누릅니다.\n3. **messages** 안의 content를 수정한 뒤 **Execute** 버튼을 누릅니다."
  },
  "servers": [
    {"url": "http://127.0.0.1:8080", "description": "로컬 게이트웨이"}
  ],
  "paths": {
    "/healthz": {
      "get": {
        "summary": "서버 상태 및 활성 로컬/API 엔진 확인",
        "description": "현재 연결 가능한 로컬 LLM(Ollama/LM Studio)과 키가 설정된 공식 API 목록을 반환합니다.",
        "responses": {"200": {"description": "정상 응답"}}
      }
    },
    "/v1/models": {
      "get": {
        "summary": "사용 가능한 모델 목록 조회 (OpenAI 호환 포맷)",
        "responses": {"200": {"description": "모델 목록 반환"}}
      }
    },
    "/v1/chat/completions": {
      "post": {
        "summary": "OpenAI 호환 채팅 요청 (로컬 LLM → 무료 API 자동 폴백)",
        "description": "표준 OpenAI Chat Completions 규격으로 요청을 보내면 로컬 LLM과 공식 무료 API를 우선순위에 따라 자동 호출합니다.",
        "parameters": [
          {
            "name": "X-Conversation-ID",
            "in": "header",
            "required": false,
            "description": "[선택] 이전 대화를 이어갈 때 사용하는 대화 ID",
            "schema": {"type": "string"}
          }
        ],
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "type": "object",
                "required": ["messages"],
                "properties": {
                  "model": {
                    "type": "string",
                    "description": "[선택] 사용할 모델명 (비우면 우선순위 기본 모델 자동 선택)"
                  },
                  "messages": {
                    "type": "array",
                    "description": "[필수] 대화 메시지 배열 (role: system/user/assistant, content: 내용)",
                    "items": {
                      "type": "object",
                      "properties": {
                        "role": {"type": "string"},
                        "content": {"type": "string"}
                      }
                    }
                  },
                  "temperature": {
                    "type": "number",
                    "description": "[선택] 창의성/무작위성 (0.0 ~ 2.0)"
                  },
                  "max_tokens": {
                    "type": "integer",
                    "description": "[선택] 최대 응답 토큰 수"
                  }
                }
              },
              "example": {
                "messages": [
                  {"role": "user", "content": "안녕! 1줄로만 답해줘."}
                ]
              }
            }
          }
        },
        "responses": {"200": {"description": "OpenAI 호환 채팅 응답"}}
      }
    }
  }
}`

const SwaggerUIHTML = `<!DOCTYPE html>
<html lang="ko">
<head>
  <meta charset="UTF-8" />
  <title>Safe-Router Swagger UI (한글 가이드)</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
  <style>
    .kor-guide {
      max-width: 1460px;
      margin: 16px auto 0;
      padding: 14px 20px;
      background: #f0fdf4;
      border-left: 4px solid #16a34a;
      border-radius: 6px;
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      color: #1e293b;
      line-height: 1.6;
    }
    .kor-guide strong { color: #15803d; }
    .kor-guide code { background: #e2e8f0; padding: 2px 6px; border-radius: 4px; }
  </style>
</head>
<body>
  <div class="kor-guide">
    <strong>빠른 테스트 안내:</strong>
    아래 초록색 <code>POST /v1/chat/completions</code> 클릭 &rarr; 오른쪽 <code>Try it out</code> 클릭 &rarr;
    <code>messages</code> 내용 수정 후 <code>Execute</code> 클릭!
    (활성 엔진은 <code>GET /healthz</code>에서 확인할 수 있습니다.)
  </div>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = function () {
      SwaggerUIBundle({
        url: "/openapi.json",
        dom_id: "#swagger-ui"
      });
    };
  </script>
</body>
</html>`
