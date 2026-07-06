# 🎓 JLPT Adapt: Intelligent Adaptive Language Learning & Comprehensive Audio Training

JLPT Adapt is a modern, offline-first personal Japanese tutor. It combines statistical psychometrics with local, cooperative AI specialists to analyze your proficiency, target gaps in your knowledge, and train reading, grammar, and oral speech comprehension dynamically.

---

## 📖 The Problem & Our Solution

Traditional language learning applications suffer from two major limitations:
1. **Static, Rigid Paths**: Students are forced through uniform flashcard decks or linear curriculums. You waste hours reviewing what you already know while struggling to find target items for what you don't.
2. **Lack of Oral Speech Training**: Most platforms ignore listening comprehension or isolate it from grammar and vocabulary practice, omitting immediate, contextual explanation of colloquial patterns or accents.

### How JLPT Adapt Addresses This:
*   **Adaptive Placement (CAT Engine)**: Starts with a Computer Adaptive Test using **Item Response Theory (IRT)** (Expected A Posteriori - EAP). The system picks questions matching your estimated ability level, converging to your true JLPT level in just 10-15 questions.
*   **Personalized Spaced Repetition (SRS Engine)**: Automatically schedules reviews for incorrect diagnostic questions using the **SuperMemo-2 (SM2)** algorithm to ensure long-term retention.
*   **Cooperative AI Specialists (Study Sensei)**: Integrates an **Orchestrator** agent coordinating four specialist nodes (**Vocab, Kanji, Grammar, and Kana**) to explain items on-demand.
*   **Local Audio Comprehension**: Grates and grades natural Japanese speech clips locally, allowing you to train ears on graded speech data without cloud streaming latency.

---

## 🛠️ System Architecture

The application runs entirely locally using a **Dual-Backend, Dual-Engine architecture**:

```
[ Frontend: React / Vite ] ──► [ Go API Service (Port 8080) ] ──► [ SQLite Database ]
             │                                │
             ▼                                ▼
[ Chat Request: Ask Sensei ] ──► [ FastAPI Service (Port 8081) ] ──► [ MCP DB Tools ]
```

1.  **Go Service (Port 8080)**: Native, high-performance API server managing SQLite database transactions, IRT computations, SM2 scheduler calculations, and static file endpoints.
2.  **FastAPI Service (Port 8081)**: Manages agent state, routing, and Model Context Protocol (MCP) tool integration.
3.  **Vite Client**: Responsive dark-mode dashboard providing progress tracking, interactive quizzes, reviews, and audio training.

---

## 🚀 Installation & Local Setup

Ensure you have **Go 1.21+**, **NodeJS 18+**, and **Python 3.10+** (with `uv` recommended) installed.

### 1. Database & Audio Seeder Setup
Seed the SQLite database and download level-graded natural speech clips from the local Hugging Face mirror:

```bash
# Set up virtual environment and install Python packages
python -m venv .venv
source .venv/bin/activate
pip install -r requirements.txt

# Run JSUT database seeder (downloads 100 level-graded speech clips)
python download_and_extract_jsut.py
```

### 2. Run the Go Backend
Build and run the compiled Go binary:

```bash
go build -o jlpt-adapt-bin main.go
./jlpt-adapt-bin
```
The Go server will start listening at `http://localhost:8080`.

### 3. Run the Python Agent Backend
Start the FastAPI server inside your virtual environment:

```bash
uvicorn app.fast_api_app:app --host 0.0.0.0 --port 8081
```
The Agent server will start listening at `http://localhost:8081`.

### 4. Run the React Frontend
Navigate to the frontend folder, install dependencies, and launch the Vite dev server:

```bash
cd frontend
npm install
npm run dev
```
Open `http://localhost:5173/` in your browser.

---

## 💡 How to Use the App

1.  **Set Your Name & API Token**: Enter your name on the landing screen. If you have a Gemini API key, input it in the Access Token field (or set the `GEMINI_API_KEY` environment variable).
2.  **Diagnostic Placement Test**: Click **Begin Placement Test**. Answer vocabulary, kanji, and grammar questions. Notice how the difficulty adaptively scales after each submit.
3.  **Interactive Dashboard**: Once finished, your estimated JLPT level (N5-N1) is displayed alongside dynamic progress charts and projections.
4.  **Daily Reviews**: Review items you missed during the test using the **SRS Card Deck**.
5.  **Ask Sensei (AI)**: When reviewing, click **Ask Sensei (AI)**. The orchestrator will coordinate the specialist agents to provide an encouraging, in-depth breakdown of particles, kanji readings, and mnemonics.
6.  **Audio Comprehension**: Select a JLPT level on the Dashboard, play the natural speech audio clip, and select all vocabulary words you hear in the recording to build native muscle memory.

---

## 🔒 Security & Code Standards

*   **Security (SPADE Audit)**: Flat credentials are never tracked. The database (`*.db`), local media files, and virtual environment folders are ignored in `.gitignore`.
*   **CORS**: Configured securely for localhost operations between the React client and dual-backends.
*   **CI/CD Pipeline**: Configured with GitHub Actions (`.github/workflows/ci.yml`) to run automatic code linting, Go compilation tests, and Node client build steps on every pull request.
