package server

const OpenAPISpecJSON = `{
  "openapi": "3.0.3",
  "info": {
    "title": "Free-API 로컬 게이트웨이",
    "version": "1.0.0",
    "description": "로컬 AI CLI(claude-cli, copilot-cli 등)와 무료 티어 LLM API를 자동 폴백으로 호출하는 로컬 HTTP 게이트웨이입니다.\n\n**사용 방법 (3단계):**\n1. 아래 **POST /freeapi/chat** 항목을 클릭해 펼칩니다.\n2. 오른쪽 **Try it out** 버튼을 누릅니다.\n3. **message**만 원하는 질문으로 바꾼 뒤 **Execute** 버튼을 누릅니다."
  },
  "servers": [
    {"url": "http://127.0.0.1:8080", "description": "로컬 게이트웨이"}
  ],
  "paths": {
    "/healthz": {
      "get": {
        "summary": "서버 상태 및 사용 가능한 AI 엔진 확인",
        "description": "현재 PC에서 바로 호출 가능한 CLI/API 목록(available_providers)을 반환합니다.",
        "responses": {
          "200": {
            "description": "정상 응답 (available_providers 배열 포함)"
          }
        }
      }
    },
    "/freeapi/chat": {
      "post": {
        "summary": "AI 채팅 요청 (자동 폴백/로테이션 지원)",
        "description": "질문을 보내면 설정된 우선순위(CLI → 무료 API)에 따라 응답을 받아옵니다. 특정 엔진만 쓰고 싶다면 provider에 'claude-cli', 'copilot-cli', 'gemini', 'groq' 등을 지정하세요.",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "type": "object",
                "required": ["message"],
                "properties": {
                  "message": {
                    "type": "string",
                    "description": "[필수] AI에게 보낼 질문 또는 프롬프트"
                  },
                  "provider": {
                    "type": "string",
                    "description": "[선택] 특정 엔진 강제 지정 (비우면 자동 폴백. 예: claude-cli, copilot-cli, gemini, groq, openrouter)"
                  },
                  "conversation_id": {
                    "type": "string",
                    "description": "[선택] 이전 대화를 이어갈 때 사용하는 대화 ID (새 대화면 비워두세요)"
                  },
                  "model": {
                    "type": "string",
                    "description": "[선택] 모델명 직접 지정 (비우면 기본 모델 사용)"
                  },
                  "system": {
                    "type": "string",
                    "description": "[선택] 시스템 프롬프트 (AI 역할/말투 지정)"
                  },
                  "timeout": {
                    "type": "integer",
                    "default": 120,
                    "description": "[선택] 응답 대기 최대 시간(초)"
                  }
                }
              },
              "example": {
                "message": "안녕! 1줄로만 자기소개해줘.",
                "provider": "claude-cli"
              }
            }
          }
        },
        "responses": {
          "200": {
            "description": "AI 응답 성공 (response, provider, conversation_id, elapsed_ms 반환)"
          }
        }
      }
    },
    "/v1/messages": {
      "post": {
        "summary": "Anthropic Messages API 호환 엔드포인트 (ANTHROPIC_BASE_URL 용)",
        "description": "Claude Code / Anthropic SDK 등에서 Base URL을 http://127.0.0.1:8080 으로 설정해 호출할 수 있습니다. stream: true(SSE)와 일반 JSON 모두 지원합니다.",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "example": {
                "model": "claude-3-5-haiku-latest",
                "max_tokens": 1024,
                "messages": [{"role": "user", "content": "안녕! 1줄로 답해줘."}]
              }
            }
          }
        },
        "responses": {
          "200": {"description": "Anthropic Message 응답 (JSON 또는 SSE)"}
        }
      }
    },
    "/v1/chat/completions": {
      "post": {
        "summary": "OpenAI Chat Completions 호환 엔드포인트",
        "description": "OpenAI SDK, Cursor, Open WebUI 등에서 Base URL을 http://127.0.0.1:8080/v1 로 설정해 호출할 수 있습니다.",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "example": {
                "model": "default",
                "messages": [{"role": "user", "content": "안녕! 1줄로 답해줘."}]
              }
            }
          }
        },
        "responses": {
          "200": {"description": "OpenAI Chat Completion 응답 (JSON 또는 SSE)"}
        }
      }
    }
  }
}`

const SwaggerUIHTML = `<!DOCTYPE html>
<html lang="ko">
<head>
  <meta charset="UTF-8" />
  <title>Free-API Swagger UI (한글 가이드)</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
  <style>
    .kor-guide {
      max-width: 1460px;
      margin: 16px auto 0;
      padding: 14px 20px;
      background: #f0f7ff;
      border-left: 4px solid #2563eb;
      border-radius: 6px;
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      color: #1e293b;
      line-height: 1.6;
    }
    .kor-guide strong { color: #1d4ed8; }
    .kor-guide code { background: #e2e8f0; padding: 2px 6px; border-radius: 4px; }
  </style>
</head>
<body>
  <div class="kor-guide">
    <strong>빠른 테스트 안내:</strong>
    아래 초록색 <code>POST /freeapi/chat</code> 클릭 &rarr; 오른쪽 <code>Try it out</code> 버튼 클릭 &rarr;
    <code>message</code> 수정 후 파란색 <code>Execute</code> 버튼 클릭!
    (현재 사용 가능한 엔진 목록은 <code>GET /healthz</code>에서 확인할 수 있습니다.)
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
