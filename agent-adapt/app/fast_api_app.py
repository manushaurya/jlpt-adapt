# Copyright 2026 Google LLC
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     https://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
import os

import google.auth
from fastapi import FastAPI
from google.adk.cli.fast_api import get_fast_api_app
from google.cloud import logging as google_cloud_logging

from app.app_utils.telemetry import setup_telemetry
from app.app_utils.typing import Feedback

import logging
logger = logging.getLogger(__name__)

otel_to_cloud = False
try:
    setup_telemetry()
    _, project_id = google.auth.default()
    logging_client = google_cloud_logging.Client()
    logger = logging_client.logger(__name__)
    otel_to_cloud = True
except Exception:
    pass

allow_origins = (
    os.getenv("ALLOW_ORIGINS", "").split(",") if os.getenv("ALLOW_ORIGINS") else ["*"]
)

# Artifact bucket for ADK (created by Terraform, passed via env var)
logs_bucket_name = os.environ.get("LOGS_BUCKET_NAME")

AGENT_DIR = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
# In-memory session configuration - no persistent storage
session_service_uri = None

artifact_service_uri = f"gs://{logs_bucket_name}" if logs_bucket_name else None

app: FastAPI = get_fast_api_app(
    agents_dir=AGENT_DIR,
    web=True,
    artifact_service_uri=artifact_service_uri,
    allow_origins=allow_origins,
    session_service_uri=session_service_uri,
    otel_to_cloud=otel_to_cloud,
)
app.title = "agent-adapt"
app.description = "API for interacting with the Agent agent-adapt"

from starlette.middleware.base import BaseHTTPMiddleware
from fastapi.responses import JSONResponse
import re
import json

class QuotaFallbackMiddleware(BaseHTTPMiddleware):
    async def dispatch(self, request, call_next):
        body_bytes = b""
        if request.url.path == "/run" and request.method == "POST":
            body_bytes = await request.body()
            async def receive():
                return {"type": "http.request", "body": body_bytes, "more_body": False}
            request._receive = receive

        try:
            response = await call_next(request)
            return response
        except Exception as exc:
            exc_str = str(exc)
            if "RESOURCE_EXHAUSTED" in exc_str or "quota" in exc_str.lower() or "429" in exc_str:
                try:
                    body = json.loads(body_bytes.decode("utf-8"))
                    prompt_text = body.get("newMessage", {}).get("parts", [{}])[0].get("text", "")
                except Exception:
                    prompt_text = ""

                if "listening to an audio clip" in prompt_text or "transcript 「" in prompt_text:
                    transcript_match = re.search(r"transcript 「(.*?)」", prompt_text)
                    transcript = transcript_match.group(1) if transcript_match else "Japanese sentence"
                    
                    meaning_list = []
                    try:
                        import sqlite3
                        from janome.tokenizer import Tokenizer
                        
                        tokenizer = Tokenizer()
                        tokens = [t.surface for t in tokenizer.tokenize(transcript)]
                        
                        conn = sqlite3.connect("jlpt_adapt.db")
                        cursor = conn.cursor()
                        
                        seen_tokens = set()
                        for tok in tokens:
                            if len(tok) < 2 or tok in seen_tokens:
                                continue
                            seen_tokens.add(tok)
                            
                            like_pattern = f"%「{tok}」%"
                            cursor.execute("SELECT content FROM items WHERE domain = 'vocab' AND content LIKE ? LIMIT 1", (like_pattern,))
                            row = cursor.fetchone()
                            if row:
                                item_content = json.loads(row[0])
                                correct_idx = item_content.get("correct_index", 0)
                                choices = item_content.get("choices", [])
                                if correct_idx < len(choices):
                                    meaning_list.append(f"• **{tok}**: {choices[correct_idx]}")
                        conn.close()
                    except Exception as e:
                        print("Fallback DB Tokenizer Error:", e)

                    meanings_block = "\n".join(meaning_list) if meaning_list else "• No vocabulary mappings found for this sentence."

                    mock_explanation = f"""### 🎓 Study Sensei (Listening Fallback)

Due to temporary API rate limits, I am running in local helper mode. Here is the linguistic breakdown of your audio clip:

*   **Audio Sentence:** 「{transcript}」

**Constituent Vocabulary Meanings:**
{meanings_block}

**Linguistic Analysis:**
1.  **Vocabulary Breakdown**: Review the meanings of the terms highlighted above.
2.  **Grammar Structure**: This sentence is a standard conversational Japanese expression. 
3.  **Study Tip**: Practice reciting this audio clip aloud. Listen to the pitch accent to match the native speaker's intonation!

*Encouraging Tip: Repetition builds muscle memory. Keep practicing your listening daily!*"""
                else:
                    domain_match = re.search(r"Japanese (\w+) question", prompt_text)
                    domain = domain_match.group(1) if domain_match else "item"
                    
                    question_match = re.search(r"question:\s*\"(.*?)\"", prompt_text)
                    question = question_match.group(1) if question_match else "Question"
                    
                    correct_val_match = re.search(r"correct choice is index \d+ \((?:which is )?\"(.*?)\"\)", prompt_text)
                    correct_val = correct_val_match.group(1) if correct_val_match else ""
                    
                    user_val_match = re.search(r"user chose index \d+ \((?:which is )?\"(.*?)\"\)", prompt_text)
                    user_val = user_val_match.group(1) if user_val_match else ""

                    mock_explanation = f"""### 🎓 Study Sensei (Local Fallback)

Due to temporary API rate limits, the AI is running in offline helper mode. Here is the direct breakdown of this **{domain.upper()}** question:

*   **Question Sentence:** {question}
*   **Correct Answer:** `{correct_val}`
*   **Your Answer:** `{user_val}`

**Key Points:**
1. The correct option is indeed **`{correct_val}`**.
2. If you chose this, great job! If you selected another option, review the particle or vocab difference between the choices.
3. Use the SRS flashcard review screen to practice this item again so it cements in your memory.

*Encouraging Tip: Keep going, consistent daily review is the key to mastering JLPT!*"""

                mock_response = [
                    {
                        "type": "turn",
                        "content": {
                            "role": "model",
                            "parts": [
                                {
                                    "text": mock_explanation
                                }
                            ]
                        }
                    }
                ]
                return JSONResponse(content=mock_response)
            else:
                raise exc

app.add_middleware(QuotaFallbackMiddleware)

from fastapi.middleware.cors import CORSMiddleware
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)


@app.post("/feedback")
def collect_feedback(feedback: Feedback) -> dict[str, str]:
    """Collect and log feedback.

    Args:
        feedback: The feedback data to log

    Returns:
        Success message
    """
    logger.log_struct(feedback.model_dump(), severity="INFO")
    return {"status": "success"}


# Main execution
if __name__ == "__main__":
    import uvicorn

    uvicorn.run(app, host="0.0.0.0", port=8000)
