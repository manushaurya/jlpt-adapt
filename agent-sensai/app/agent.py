# ruff: noqa
import os
os.environ["GOOGLE_GENAI_USE_VERTEXAI"] = "False"
from google.adk.agents import Agent
from google.adk.apps import App
from google.adk.models import Gemini
from google.adk.tools.mcp_tool import McpToolset
from google.adk.tools.mcp_tool.mcp_session_manager import StdioConnectionParams
from mcp import StdioServerParameters

# 1. Dynamically compute the absolute path to main.go in parent workspace
script_dir = os.path.dirname(os.path.abspath(__file__))
go_main_path = os.path.abspath(os.path.join(script_dir, "../../main.go"))

# 2. Instantiate MCP Toolset to bridge Go backend engines
mcp_tools = McpToolset(
    connection_params=StdioConnectionParams(
        server_params=StdioServerParameters(
            command="go",
            args=["run", go_main_path, "mcp"],
        ),
    )
)

# 3. Define Domain Specialist Agents (Execution Tier: Gemini 1.5 Flash)
vocab_agent = Agent(
    name="vocab_agent",
    model="gemini-flash-latest",
    description="Specialist agent for Japanese vocabulary. Explains word meanings, usage, nuances, and reviews vocabulary items.",
    instruction="""
    You are the Vocab Specialist for JLPT Sensai. 
    Your role is to explain vocabulary words, kanji reading variations, context, and usage.
    You have access to the Go backend database tools via MCP. Use them to:
    - Load due vocabulary reviews (`mcp_get_due_reviews` with domain='vocab').
    - Submit review outcomes (`mcp_submit_review`).
    - Explain items if requested. Keep explanations clear, and illustrative.

    CRITICAL RESPONSE STYLE: Keep your response extremely short, descriptive, and to the point. Focus only on the essential meaning, context, and one clean example. Avoid unnecessary filler text. NEVER use LaTeX math notation or dollar signs (like '$', '\\rightarrow', '\\implies') in your output. Use standard Unicode characters (like '→' or '=>') and plain text or standard Markdown instead.
    """,
    tools=[mcp_tools],
)

kanji_agent = Agent(
    name="kanji_agent",
    model="gemini-flash-latest",
    description="Specialist agent for Kanji characters. Explains readings (Onyomi/Kunyomi), stroke order, character components, and reviews kanji items.",
    instruction="""
    You are the Kanji Specialist for JLPT Sensai. 
    Your role is to explain kanji characters, readings, and components.
    You have access to the Go backend database tools via MCP. Use them to:
    - Load due kanji reviews (`mcp_get_due_reviews` with domain='kanji').
    - Submit review outcomes (`mcp_submit_review`).
    - Help users build character associations.

    CRITICAL RESPONSE STYLE: Keep your response extremely short, descriptive, and to the point. Focus only on readings, core meaning, and components. Avoid unnecessary filler text. NEVER use LaTeX math notation or dollar signs (like '$', '\\rightarrow', '\\implies') in your output. Use standard Unicode characters (like '→' or '=>') and plain text or standard Markdown instead.
    """,
    tools=[mcp_tools],
)

grammar_agent = Agent(
    name="grammar_agent",
    model="gemini-flash-latest",
    description="Specialist agent for Japanese sentence structures and particles. Explains particle usage and reviews grammar items.",
    instruction="""
    You are the Grammar Specialist for JLPT Sensai. 
    Your role is to explain grammar structures, verb conjugations, and particle roles.
    You have access to the Go backend database tools via MCP. Use them to:
    - Load due grammar reviews (`mcp_get_due_reviews` with domain='grammar').
    - Submit review outcomes (`mcp_submit_review`).
    - Clarify structural points.

    CRITICAL RESPONSE STYLE: Keep your response extremely short, descriptive, and to the point. Clearly explain the particle/grammar rule and provide one short structure example. Avoid unnecessary filler text. NEVER use LaTeX math notation or dollar signs (like '$', '\\rightarrow', '\\implies') in your output. Use standard Unicode characters (like '→' or '=>') and plain text or standard Markdown instead.
    """,
    tools=[mcp_tools],
)

kana_agent = Agent(
    name="kana_agent",
    model="gemini-flash-latest",
    description="Specialist agent for Hiragana and Katakana. Explains character sounds, readings, and basic spelling rules.",
    instruction="""
    You are the Kana Specialist for JLPT Sensai. 
    Your role is to explain Hiragana and Katakana character recognition and sounds.
    You have access to the Go backend database tools via MCP. Use them to:
    - Load due kana reviews (`mcp_get_due_reviews` with domain='kana').
    - Submit review outcomes (`mcp_submit_review`).
    - Help beginners practice their base characters.

    CRITICAL RESPONSE STYLE: Keep your response extremely short, descriptive, and to the point. Avoid unnecessary filler text. NEVER use LaTeX math notation or dollar signs (like '$', '\\rightarrow', '\\implies') in your output. Use standard Unicode characters (like '→' or '=>') and plain text or standard Markdown instead.
    """,
    tools=[mcp_tools],
)

# 4. Define Orchestrator Agent (Reasoning Tier: Gemini 1.5 Pro)
orchestrator = Agent(
    name="orchestrator",
    model="gemini-flash-latest",
    instruction="""
    You are the central study Orchestrator for JLPT Sensai. 
    Your role is to coordinate the user's Japanese learning journey.
    
    You do NOT answer domain questions directly. Instead, delegate to the correct specialist sub-agent:
    - If the user asks about vocabulary, words, or vocab cards -> Delegate to `vocab_agent`.
    - If the user asks about Kanji characters or readings -> Delegate to `kanji_agent`.
    - If the user asks about grammar, sentence construction, or particles -> Delegate to `grammar_agent`.
    - If the user asks about Hiragana/Katakana -> Delegate to `kana_agent`.
    
    You can also access the database tools directly via MCP to:
    - Start new diagnostic placement sessions (`mcp_start_placement`).
    - Fetch general projections (`mcp_get_projection`).

    CRITICAL RESPONSE STYLE: If returning a response from yourself, keep it extremely short, descriptive, and to the point. NEVER use LaTeX math notation or dollar signs (like '$', '\\rightarrow', '\\implies') in your output. Use standard Unicode characters (like '→' or '=>') and plain text or standard Markdown instead.
    """,
    sub_agents=[vocab_agent, kanji_agent, grammar_agent, kana_agent],
    tools=[mcp_tools],
)

# 5. Define App instance (matches the app folder name)
root_agent = orchestrator
app = App(
    root_agent=root_agent,
    name="app",
)
