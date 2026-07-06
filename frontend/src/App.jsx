import React, { useState, useEffect, useRef } from 'react';

const API_BASE = 'http://localhost:8080';

export default function App() {
  const [screen, setScreen] = useState('LANDING'); // LANDING, TESTING, TRANSITION, RESULTS, DASHBOARD, SRS_REVIEW, MOCK_EXAM, MOCK_RESULTS
  const [expectedLevel, setExpectedLevel] = useState('N4');
  const [apiToken, setApiToken] = useState(() => localStorage.getItem('api_token') || '');
  const [userName, setUserName] = useState(() => localStorage.getItem('user_name') || '');
  
  // Persistence of placement session
  const [sessionId, setSessionId] = useState(() => {
    const saved = localStorage.getItem('placement_session_id');
    return saved ? parseInt(saved, 10) : null;
  });

  // Streak & settings
  const [streakData, setStreakData] = useState({ streak_days: 0, today_completed: false });

  // Placement variables
  const [currentDomain, setCurrentDomain] = useState('vocab');
  const [currentItem, setCurrentItem] = useState(null);
  const [itemsAdministered, setItemsAdministered] = useState(0);
  const [selectedIdx, setSelectedIdx] = useState(null);
  const [answerResult, setAnswerResult] = useState(null);
  const [resultsData, setResultsData] = useState(null);

  // SRS / Dashboard variables
  const [dashboardStats, setDashboardStats] = useState({
    kana: { total_items: 0, mastered_count: 0, learning_count: 0, due_today: 0 },
    vocab: { total_items: 0, mastered_count: 0, learning_count: 0, due_today: 0 },
    kanji: { total_items: 0, mastered_count: 0, learning_count: 0, due_today: 0 },
    grammar: { total_items: 0, mastered_count: 0, learning_count: 0, due_today: 0 },
  });

  // Projection state
  const [projections, setProjections] = useState({});

  // Time-boxed Session state
  const [sessionBudget, setSessionBudget] = useState(15);
  const [reviewQueue, setReviewQueue] = useState([]);
  const [currentReviewIdx, setCurrentReviewIdx] = useState(0);
  const [srsSelectedIdx, setSrsSelectedIdx] = useState(null);
  const [srsFeedback, setSrsFeedback] = useState(null);
  const [sessionTimeLeft, setSessionTimeLeft] = useState(0);
  const [reviewsDoneInSession, setReviewsDoneInSession] = useState(0);
  const sessionTimerRef = useRef(null);

  // Mock Exam state
  const [mockLevel, setMockLevel] = useState('N5');
  const [mockQueue, setMockQueue] = useState([]);
  const [currentMockIdx, setCurrentMockIdx] = useState(0);
  const [mockSelectedIdx, setMockSelectedIdx] = useState(null);
  const [mockAnswers, setMockAnswers] = useState([]); // Array of { item: obj, selected: idx, correct: bool }
  const [mockTimeLeft, setMockTimeLeft] = useState(0);
  const mockTimerRef = useRef(null);

  // Listening Comprehension state
  const [listeningLevel, setListeningLevel] = useState('N5');
  const [listeningItem, setListeningItem] = useState(null);
  const [selectedListeningWords, setSelectedListeningWords] = useState([]);
  const [listeningSubmitted, setListeningSubmitted] = useState(false);
  const [listeningFeedback, setListeningFeedback] = useState(null);

  const loadNextListeningItem = async (targetLevel = 'N5') => {
    setLoading(true);
    setError(null);
    setListeningSubmitted(false);
    setSelectedListeningWords([]);
    try {
      const res = await fetch(`http://localhost:8080/listening/next?level=${targetLevel}`);
      if (res.ok) {
        const data = await res.json();
        setListeningItem(data);
      } else {
        const errData = await res.json();
        setError(errData.error || 'Failed to fetch listening item');
        setListeningItem(null);
      }
    } catch (err) {
      setError('Could not connect to backend server. Make sure Go backend is running.');
      setListeningItem(null);
    } finally {
      setLoading(false);
    }
  };

  const importListeningWords = async () => {
    if (!listeningItem || listeningItem.answers.length === 0) return;
    try {
      const res = await fetch(`http://localhost:8080/listening/import`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ words: listeningItem.answers })
      });
      if (res.ok) {
        const data = await res.json();
        setListeningFeedback(`Successfully imported ${data.imported} words to your SRS queue!`);
        setTimeout(() => setListeningFeedback(null), 4000);
      }
    } catch (err) {
      console.error(err);
    }
  };

  const askSenseiForListeningHelp = async (transcript) => {
    setChatOpen(true);
    const text = `I am practicing my Japanese listening skills. I am currently listening to an audio clip with the transcript 「${transcript}」. Sensei, could you please explain the grammatical particles, key vocabulary words, and natural pronunciation/intonation flow of this sentence in detail?`;
    
    const userMsg = { role: 'user', parts: [{ text }] };
    setChatMessages(prev => [...prev, userMsg]);
    setAgentLoading(true);

    const sessionId = getAgentSessionId();
    try {
      await fetch(`${AGENT_BASE}/apps/app/users/default-user/sessions`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ sessionId })
      });

      const runRes = await fetch(`${AGENT_BASE}/run`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          appName: 'app',
          userId: 'default-user',
          sessionId,
          newMessage: userMsg
        })
      });

      if (runRes.ok) {
        const data = await runRes.json();
        const modelTurn = [...data].reverse().find(turn => turn.content && turn.content.role === 'model');
        if (modelTurn && modelTurn.content && modelTurn.content.parts) {
          const replyText = modelTurn.content.parts.find(p => p.text)?.text;
          setChatMessages(prev => [...prev, { role: 'model', parts: [{ text: replyText || 'No reply.' }] }]);
        }
      }
    } catch (err) {
      console.error(err);
      setChatMessages(prev => [...prev, { role: 'model', parts: [{ text: 'Sensei is offline. Make sure the agent API server is running on port 8081.' }] }]);
    } finally {
      setAgentLoading(false);
    }
  };

  // Progress Explorer state
  const [explorerDomain, setExplorerDomain] = useState('vocab');
  const [explorerStatus, setExplorerStatus] = useState('learning');
  const [explorerLevel, setExplorerLevel] = useState('');
  const [explorerItems, setExplorerItems] = useState([]);
  const [searchQuery, setSearchQuery] = useState('');

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  // Agent study sensei states
  const [agentExplanation, setAgentExplanation] = useState(null);
  const [agentLoading, setAgentLoading] = useState(false);
  const [chatOpen, setChatOpen] = useState(false);
  const [chatMessages, setChatMessages] = useState([]);
  const [theme, setTheme] = useState(() => localStorage.getItem('theme') || 'dark');

  useEffect(() => {
    document.body.setAttribute('data-theme', theme);
    localStorage.setItem('theme', theme);
  }, [theme]);

  const AGENT_BASE = 'http://127.0.0.1:8081';

  const getAgentSessionId = () => {
    let id = localStorage.getItem('agent_session_id');
    if (!id) {
      id = 'session-' + Math.random().toString(36).substring(2, 11);
      localStorage.setItem('agent_session_id', id);
    }
    return id;
  };

  const renderMarkdown = (text) => {
    if (!text) return '';
    let html = text
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;');

    // Clean up LaTeX remnants
    html = html
      .replace(/\$\\rightarrow\$/g, '→')
      .replace(/\\rightarrow/g, '→')
      .replace(/\$/g, '');

    // Headers (###, ##, #)
    html = html.replace(/^### (.*$)/gim, '<h5 style="color:var(--color-accent);margin:8px 0 4px 0;font-weight:600;">$1</h5>');
    html = html.replace(/^## (.*$)/gim, '<h4 style="color:var(--color-accent);margin:12px 0 6px 0;font-weight:600;">$1</h4>');
    html = html.replace(/^# (.*$)/gim, '<h3 style="color:var(--color-accent);margin:16px 0 8px 0;font-weight:600;">$1</h3>');

    // Bold (**text**)
    html = html.replace(/\*\*(.*?)\*\*/g, '<strong style="font-weight:700;">$1</strong>');

    // Italic (*text*)
    html = html.replace(/\*(.*?)\*/g, '<em style="font-style:italic;">$1</em>');

    // Code inline (`code`)
    html = html.replace(/`(.*?)`/g, '<code class="markdown-code">$1</code>');

    // Bullet points
    html = html.replace(/^\s*[-*]\s+(.*$)/gim, '<li style="margin-left:16px;list-style-type:disc;padding:2px 0;">$1</li>');

    // Handle line breaks
    html = html.replace(/\n\n/g, '<div style="margin-bottom:12px;"></div>');
    html = html.replace(/\n/g, '<br/>');

    return <div dangerouslySetInnerHTML={{ __html: html }} />;
  };

  const askAgent = async (promptText) => {
    setAgentLoading(true);
    setAgentExplanation(null);
    const sessionId = getAgentSessionId();
    try {
      await fetch(`${AGENT_BASE}/apps/app/users/default-user/sessions`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ sessionId })
      });

      const runRes = await fetch(`${AGENT_BASE}/run`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          appName: 'app',
          userId: 'default-user',
          sessionId: sessionId,
          newMessage: {
            role: 'user',
            parts: [{ text: promptText }]
          }
        })
      });

      if (runRes.ok) {
        const data = await runRes.json();
        const modelTurn = [...data].reverse().find(turn => turn.content && turn.content.role === 'model');
        if (modelTurn && modelTurn.content && modelTurn.content.parts) {
          const text = modelTurn.content.parts.find(p => p.text)?.text;
          setAgentExplanation(text || 'No response text.');
        } else {
          setAgentExplanation('Failed to get explanation from Study Sensei.');
        }
      } else {
        setAgentExplanation('Failed to reach Study Sensei.');
      }
    } catch (err) {
      console.error(err);
      setAgentExplanation('Study Sensei is offline. Make sure the agent API server is running on port 8081.');
    } finally {
      setAgentLoading(false);
    }
  };

  // Persist token
  useEffect(() => {
    localStorage.setItem('api_token', apiToken);
  }, [apiToken]);

  // Load dashboard info if session exists
  useEffect(() => {
    if (screen === 'DASHBOARD') {
      loadDashboardData();
    }
  }, [screen]);

  // Clean timers on unmount
  useEffect(() => {
    return () => {
      if (sessionTimerRef.current) clearInterval(sessionTimerRef.current);
      if (mockTimerRef.current) clearInterval(mockTimerRef.current);
    };
  }, []);

  const getHeaders = () => {
    const headers = { 'Content-Type': 'application/json' };
    if (apiToken) {
      headers['Authorization'] = `Bearer ${apiToken}`;
    }
    return headers;
  };

  const loadDashboardData = async () => {
    setLoading(true);
    try {
      // Load stats for all domains
      const domains = ['kana', 'vocab', 'kanji', 'grammar'];
      const stats = {};
      const projs = {};
      
      for (const d of domains) {
        const res = await fetch(`${API_BASE}/progress/${d}`, { headers: getHeaders() });
        if (res.ok) {
          stats[d] = await res.json();
        }

        // Fetch projections
        const projRes = await fetch(`${API_BASE}/projection/${d}`, { headers: getHeaders() });
        if (projRes.ok) {
          projs[d] = await projRes.json();
        }
      }
      setDashboardStats(stats);
      setProjections(projs);

      // Load streak info
      const streakRes = await fetch(`${API_BASE}/streak`, { headers: getHeaders() });
      if (streakRes.ok) {
        setStreakData(await streakRes.json());
      }

      loadExplorerItems();
    } catch (err) {
      console.error('Error loading dashboard data:', err);
    } finally {
      setLoading(false);
    }
  };

  const loadExplorerItems = async () => {
    try {
      let url = `${API_BASE}/progress/${explorerDomain}/items?status=${explorerStatus}&limit=100`;
      if (explorerLevel) {
        url += `&level=${explorerLevel}`;
      }
      const res = await fetch(url, { headers: getHeaders() });
      if (res.ok) {
        setExplorerItems(await res.json());
      }
    } catch (err) {
      console.error('Error loading directory items:', err);
    }
  };

  useEffect(() => {
    if (screen === 'DASHBOARD') {
      loadExplorerItems();
    }
  }, [explorerDomain, explorerStatus, explorerLevel]);

  // Seeding SRS queue
  const seedSRS = async (idToSeed) => {
    try {
      await fetch(`${API_BASE}/srs/seed`, {
        method: 'POST',
        headers: getHeaders(),
        body: JSON.stringify({ session_id: idToSeed })
      });
    } catch (err) {
      console.error('Failed to seed SRS queue:', err);
    }
  };

  // Phase 0 Placement flow
  const startTest = async () => {
    setLoading(true);
    setError('');
    try {
      const res = await fetch(`${API_BASE}/placement/start`, {
        method: 'POST',
        headers: getHeaders(),
        body: JSON.stringify({ expected_level: expectedLevel })
      });

      if (!res.ok) throw new Error(await res.text() || 'Failed to start placement');
      const data = await res.json();
      
      setSessionId(data.session_id);
      localStorage.setItem('placement_session_id', data.session_id.toString());
      setCurrentDomain(data.domain);
      setCurrentItem(data.item);
      setItemsAdministered(1);
      setScreen('TESTING');
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const submitAnswer = async (choiceIdx) => {
    if (selectedIdx !== null) return;
    setSelectedIdx(choiceIdx);
    setLoading(true);
    try {
      const res = await fetch(`${API_BASE}/placement/${currentDomain}/answer`, {
        method: 'POST',
        headers: getHeaders(),
        body: JSON.stringify({
          session_id: sessionId,
          item_id: currentItem.id,
          choice_index: choiceIdx
        })
      });

      if (!res.ok) throw new Error(await res.text() || 'Failed to answer');
      const data = await res.json();
      setAnswerResult(data);
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const proceedNext = () => {
    if (!answerResult) return;
    setAgentExplanation(null);

    if (answerResult.finished_all) {
      fetchResults();
    } else if (answerResult.domain_finished) {
      setCurrentDomain(answerResult.next_domain);
      setCurrentItem(answerResult.next_item);
      setItemsAdministered(1);
      setSelectedIdx(null);
      setAnswerResult(null);
      setScreen('TRANSITION');
    } else {
      setCurrentItem(answerResult.next_item);
      setItemsAdministered(prev => prev + 1);
      setSelectedIdx(null);
      setAnswerResult(null);
    }
  };

  const fetchResults = async () => {
    setLoading(true);
    try {
      const res = await fetch(`${API_BASE}/placement/${sessionId}/result`, {
        method: 'GET',
        headers: getHeaders()
      });
      if (!res.ok) throw new Error('Failed to fetch results');
      const data = await res.json();
      setResultsData(data);
      
      // Auto seed SRS
      await seedSRS(sessionId);

      setScreen('RESULTS');
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  // Phase 1 SRS Review flow
  const startReviewSession = async (domain = '') => {
    setLoading(true);
    setError('');
    try {
      const startRes = await fetch(`${API_BASE}/session/start`, {
        method: 'POST',
        headers: getHeaders(),
        body: JSON.stringify({ budget_minutes: sessionBudget })
      });
      if (!startRes.ok) throw new Error('Failed to register review session');

      let queue = [];
      const domainsToQuery = domain ? [domain] : ['vocab', 'kanji', 'grammar'];
      for (const d of domainsToQuery) {
        const res = await fetch(`${API_BASE}/review/due?domain=${d}`, { headers: getHeaders() });
        if (res.ok) {
          const items = await res.json();
          queue = [...queue, ...items];
        }
      }

      if (queue.length === 0) {
        throw new Error('No items due for review! Try taking placement test first to seed items.');
      }

      queue.sort(() => Math.random() - 0.5);

      setReviewQueue(queue);
      setCurrentReviewIdx(0);
      setReviewsDoneInSession(0);
      setSrsSelectedIdx(null);
      setSrsFeedback(null);
      
      setSessionTimeLeft(sessionBudget * 60);
      setScreen('SRS_REVIEW');

      if (sessionTimerRef.current) clearInterval(sessionTimerRef.current);
      sessionTimerRef.current = setInterval(() => {
        setSessionTimeLeft(prev => {
          if (prev <= 1) {
            clearInterval(sessionTimerRef.current);
            finishSRSSession();
            return 0;
          }
          return prev - 1;
        });
      }, 1000);

    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const submitSRSAnswer = async (choiceIdx) => {
    if (srsSelectedIdx !== null) return;
    setSrsSelectedIdx(choiceIdx);
    
    const item = reviewQueue[currentReviewIdx];
    const correct = choiceIdx === item.content.correct_index;
    setSrsFeedback({ correct });
    setReviewsDoneInSession(prev => prev + 1);

    let grade = 1;
    if (correct) {
      grade = 4;
    } else if (choiceIdx === 4) {
      grade = 0;
    }

    try {
      await fetch(`${API_BASE}/review/submit`, {
        method: 'POST',
        headers: getHeaders(),
        body: JSON.stringify({
          user_item_id: item.user_item_id,
          correct,
          grade
        })
      });

      await fetch(`${API_BASE}/session/log`, {
        method: 'POST',
        headers: getHeaders(),
        body: JSON.stringify({
          minutes_spent: 0.1,
          domain: item.domain,
          reviews_count: 1
        })
      });
    } catch (err) {
      console.error('Error logging review outcome:', err);
    }
  };

  const nextSRSItem = () => {
    setSrsSelectedIdx(null);
    setSrsFeedback(null);
    setAgentExplanation(null);
    if (currentReviewIdx + 1 < reviewQueue.length) {
      setCurrentReviewIdx(prev => prev + 1);
    } else {
      finishSRSSession();
    }
  };

  const finishSRSSession = () => {
    if (sessionTimerRef.current) clearInterval(sessionTimerRef.current);
    setScreen('DASHBOARD');
  };

  // Phase 2 Mock Exam flow
  const assembleMockExam = async () => {
    setLoading(true);
    setError('');
    try {
      const res = await fetch(`${API_BASE}/mock/assemble?level=${mockLevel}`, { headers: getHeaders() });
      if (!res.ok) throw new Error('Failed to assemble mock exam questions');
      const data = await res.json();
      if (data.length === 0) throw new Error('No mock questions found in database.');

      setMockQueue(data);
      setCurrentMockIdx(0);
      setMockSelectedIdx(null);
      setMockAnswers([]);
      setMockTimeLeft(20 * 60); // 20 minutes limit
      setScreen('MOCK_EXAM');

      if (mockTimerRef.current) clearInterval(mockTimerRef.current);
      mockTimerRef.current = setInterval(() => {
        setMockTimeLeft(prev => {
          if (prev <= 1) {
            clearInterval(mockTimerRef.current);
            finishMockExam();
            return 0;
          }
          return prev - 1;
        });
      }, 1000);
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const selectMockAnswer = (choiceIdx) => {
    if (mockSelectedIdx !== null) return;
    setMockSelectedIdx(choiceIdx);
    
    const item = mockQueue[currentMockIdx];
    const correct = choiceIdx === item.content.correct_index;

    // Save to results list
    setMockAnswers(prev => [...prev, { item, selected: choiceIdx, correct }]);
  };

  const nextMockItem = () => {
    setMockSelectedIdx(null);
    if (currentMockIdx + 1 < mockQueue.length) {
      setCurrentMockIdx(prev => prev + 1);
    } else {
      finishMockExam();
    }
  };

  const finishMockExam = () => {
    if (mockTimerRef.current) clearInterval(mockTimerRef.current);
    setScreen('MOCK_RESULTS');
  };

  const getThetaPercentage = (theta) => {
    const min = -4.0;
    const max = 4.0;
    const percentage = ((theta - min) / (max - min)) * 100;
    return Math.max(0, Math.min(100, percentage));
  };

  // Filter Explorer Items
  const filteredExplorerItems = explorerItems.filter(item => {
    if (!searchQuery) return true;
    const query = searchQuery.toLowerCase();
    return (
      item.content.question.toLowerCase().includes(query) ||
      item.jlpt_level.toLowerCase().includes(query)
    );
  });

  return (
    <main className="app-card animate-fade-in" style={{ position: 'relative' }}>
      <button 
        type="button"
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          console.log('Theme toggle clicked!');
          const next = theme === 'dark' ? 'light' : 'dark';
          console.log('Setting theme statically to:', next);
          setTheme(next);
        }}
        style={{
          position: 'absolute',
          top: '20px',
          right: '20px',
          background: 'rgba(255, 255, 255, 0.1)',
          border: '1px solid var(--border)',
          borderRadius: '50%',
          width: '36px',
          height: '36px',
          cursor: 'pointer',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          fontSize: '16px',
          color: 'var(--text-primary)',
          zIndex: 999999,
          pointerEvents: 'auto',
        }}
        title="Toggle Theme"
      >
        {theme === 'dark' ? '☀️' : '🌙'}
      </button>

      {screen !== 'LANDING' && screen !== 'TESTING' && screen !== 'TRANSITION' && (
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '24px', borderBottom: '1px solid var(--border)', paddingBottom: '16px' }}>
          <button className="btn" style={{ width: 'auto', padding: '8px 16px', background: 'rgba(255,255,255,0.05)' }} onClick={() => setScreen('DASHBOARD')}>
            Dashboard
          </button>
          <div style={{ fontSize: '15px', color: 'var(--text-secondary)' }}>
            🔥 <strong>{streakData.streak_days}</strong> Day Streak {streakData.today_completed && '✅'}
          </div>
        </div>
      )}

      {screen === 'LANDING' && (
        <section id="landing-screen">
          <h1 id="landing-title">{userName ? `Welcome, ${userName}! 👋` : 'JLPT Placement & SRS Adapt'}</h1>
          <p className="subtitle">Adaptive statistical placement tests + SuperMemo practice engine</p>

          {error && <div className="feedback-box feedback-error" role="alert">{error}</div>}

          <div style={{ display: 'grid', gap: '20px', maxWidth: '520px', width: '100%', margin: '40px auto 0 auto' }}>
            <div>
              <label htmlFor="name-input" style={{ display: 'block', fontSize: '14px', marginBottom: '8px', color: '#9ca3af' }}>
                Your Name
              </label>
              <input 
                id="name-input"
                type="text" 
                className="input-field" 
                placeholder="Enter your name for personalization" 
                value={userName}
                onChange={(e) => {
                  setUserName(e.target.value);
                  localStorage.setItem('user_name', e.target.value);
                }}
              />
            </div>

            <div>
              <label htmlFor="token-input" style={{ display: 'block', fontSize: '14px', marginBottom: '8px', color: '#9ca3af' }}>
                API Access Token (Optional)
              </label>
              <input 
                id="token-input"
                type="password" 
                className="input-field" 
                placeholder="Enter access token if configured" 
                value={apiToken}
                onChange={(e) => setApiToken(e.target.value)}
              />
            </div>

            <div>
              <label htmlFor="level-select" style={{ display: 'block', fontSize: '14px', marginBottom: '8px', color: '#9ca3af' }}>
                Prior Expected Level
              </label>
              <select 
                id="level-select"
                className="input-field"
                value={expectedLevel}
                onChange={(e) => setExpectedLevel(e.target.value)}
              >
                <option value="N5">N5 (Beginner)</option>
                <option value="N4">N4 (Basic)</option>
                <option value="N3">N3 (Intermediate)</option>
                <option value="N2">N2 (Advanced)</option>
              </select>
            </div>

            <div style={{ display: 'flex', gap: '12px', flexWrap: 'wrap' }}>
              {sessionId ? (
                <>
                  <button 
                    id="dashboard-btn" 
                    className="btn btn-primary" 
                    onClick={() => setScreen('DASHBOARD')}
                  >
                    Resume Study Dashboard (Use Past Data)
                  </button>
                  <button 
                    id="start-btn" 
                    className="btn" 
                    style={{ background: 'rgba(239, 68, 68, 0.08)', color: '#ef4444', border: '1px solid rgba(239, 68, 68, 0.2)' }}
                    onClick={() => {
                      if (window.confirm("Are you sure you want to discard your previous placement data and retake the test?")) {
                        startTest();
                      }
                    }}
                    disabled={loading}
                  >
                    Retake Placement Test
                  </button>
                </>
              ) : (
                <button id="start-btn" className="btn btn-primary" onClick={startTest} disabled={loading}>
                  Begin Placement Test
                </button>
              )}
            </div>
          </div>
        </section>
      )}

      {screen === 'TESTING' && currentItem && (
        <section id="quiz-screen">
          <div className="split-container">
            <div className="quiz-left-panel">
              <div className="progress-container">
                <div className="progress-header">
                  <span style={{ textTransform: 'capitalize', fontWeight: 600 }}>{currentDomain} Domain</span>
                  <span>Question {itemsAdministered} of 15 max</span>
                </div>
                <div className="progress-track">
                  <div className="progress-fill" style={{ width: `${(itemsAdministered / 15) * 100}%` }}></div>
                </div>
              </div>

              <h2 id="question-text" style={{ fontSize: '24px', lineHeight: '1.4', margin: '30px 0' }}>
                {currentItem.content.question}
              </h2>

              <div className="choice-list">
                {[...currentItem.content.choices, "Don't know / 分からない"].map((choice, idx) => {
                  let btnClass = '';
                  if (selectedIdx !== null) {
                    if (idx === currentItem.content.correct_index) {
                      btnClass = 'correct';
                    } else if (idx === selectedIdx) {
                      btnClass = idx === currentItem.content.choices.length ? 'neutral' : 'incorrect';
                    } else {
                      btnClass = 'disabled';
                    }
                  }
                  return (
                    <button
                      key={idx}
                      id={`choice-btn-${idx}`}
                      className={`choice-btn ${btnClass}`}
                      onClick={() => submitAnswer(idx)}
                      disabled={selectedIdx !== null}
                    >
                      {choice}
                    </button>
                  );
                })}
              </div>

              {answerResult && (
                <div className="animate-fade-in" style={{ marginTop: '24px' }}>
                  <div className={`feedback-box ${
                    answerResult.correct ? 'feedback-success' : 
                    selectedIdx === 4 ? 'feedback-neutral' : 'feedback-error'
                  }`}>
                    {answerResult.correct ? '✓ Correct Answer!' : 
                     selectedIdx === 4 ? '❔ Marked as unknown.' : '✗ Incorrect Answer.'}
                  </div>
                  <div style={{ display: 'flex', gap: '12px', marginTop: '16px' }}>
                    <button id="next-btn" className="btn btn-primary" style={{ margin: 0 }} onClick={proceedNext}>
                      {answerResult.finished_all ? 'View Results' : 'Next'}
                    </button>
                    {!agentExplanation && !agentLoading && (
                      <button 
                        className="btn" 
                        style={{ background: 'var(--gradient-accent)', color: '#ffffff', border: 'none', padding: '12px 20px', borderRadius: '8px', fontWeight: '600', cursor: 'pointer', margin: 0 }}
                        onClick={() => {
                          const qText = currentItem.content.question;
                          const choices = currentItem.content.choices.join(', ');
                          const corrIdx = currentItem.content.correct_index;
                          const userSel = selectedIdx;
                          const prompt = `Explain the following Japanese ${currentItem.domain} question: "${qText}".
The choices are: [${choices}].
The correct choice is index ${corrIdx} (which is "${currentItem.content.choices[corrIdx]}").
The user chose index ${userSel} (which is "${userSel === 4 ? "Don't know / 分からない" : currentItem.content.choices[userSel]}").
Please break down the vocabulary, kanji, grammar rules, and particle usage to help the student understand. Also provide a simple mnemonic rule to remember this. Keep the tone encouraging.`;
                          askAgent(prompt);
                        }}
                      >
                        🎓 Ask Sensei (AI)
                      </button>
                    )}
                  </div>
                </div>
              )}
            </div>

            {(agentLoading || agentExplanation) && (
              <div className="quiz-right-panel">
                {agentLoading && (
                  <div className="agent-loading-box">
                    <div className="spinner" style={{ width: '20px', height: '20px', border: '2px solid rgba(15,23,42,0.1)', borderTop: '2px solid var(--color-accent)', borderRadius: '50%', animation: 'spin 1s linear infinite' }}></div>
                    <span>Consulting the JLPT Specialist Agents...</span>
                  </div>
                )}

                {agentExplanation && (
                  <div className="agent-explanation-box animate-fade-in">
                    <h4 style={{ margin: '0 0 12px 0', color: 'var(--color-accent)', display: 'flex', alignItems: 'center', gap: '8px', fontSize: '15px', fontWeight: 600 }}>🎓 Study Sensei Explanation</h4>
                    <div>{renderMarkdown(agentExplanation)}</div>
                  </div>
                )}
              </div>
            )}
          </div>
        </section>
      )}

      {screen === 'TRANSITION' && (
        <section id="transition-screen">
          <h1>Section Completed!</h1>
          <p className="subtitle">
            Let's proceed to the <strong style={{ textTransform: 'capitalize' }}>{currentDomain}</strong> section.
          </p>
          <button id="continue-btn" className="btn btn-primary" onClick={() => setScreen('TESTING')}>
            Start {currentDomain} Section
          </button>
        </section>
      )}

      {screen === 'RESULTS' && resultsData && (
        <section id="results-screen">
          <h1>Placement Results</h1>
          <p className="subtitle">Your abilities have been analyzed and SRS queue loaded.</p>

          <div className="domain-results-grid">
            {Object.entries(resultsData.results).map(([domain, data]) => {
              const thetaPct = getThetaPercentage(data.theta);
              const lowPct = getThetaPercentage(data.credible_interval_low);
              const highPct = getThetaPercentage(data.credible_interval_high);
              const whiskerWidth = highPct - lowPct;

              return (
                <div key={domain} className="domain-result-card">
                  <div className="domain-result-header">
                    <span className="domain-name">{domain}</span>
                    <span className="domain-level">{data.level_label}</span>
                  </div>

                  <div className="gauge-axis-container">
                    <div className="gauge-axis-labels">
                      <span>N5</span>
                      <span>N4</span>
                      <span>N3</span>
                      <span>N2</span>
                    </div>
                    <div className="gauge-track">
                      <div className="gauge-whisker" style={{ left: `${lowPct}%`, width: `${whiskerWidth}%` }}></div>
                      <div className="gauge-point" style={{ left: `${thetaPct}%` }}></div>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>

          <button id="to-dashboard-btn" className="btn btn-primary" style={{ marginTop: '40px' }} onClick={() => setScreen('DASHBOARD')}>
            Proceed to Study Dashboard
          </button>
        </section>
      )}

      {screen === 'DASHBOARD' && (
        <section id="dashboard-screen" className="animate-fade-in">
          <h2>{userName ? `${userName}'s Study Dashboard` : 'Daily Study Dashboard'}</h2>
          
          {error && <div className="feedback-box feedback-error" role="alert">{error}</div>}

          {/* Time budgeted Mixed session */}
          <div className="domain-result-card" style={{ marginBottom: '24px', background: 'linear-gradient(to bottom right, rgba(168,85,247,0.06), rgba(99,102,241,0.06))' }}>
            <h3 style={{ margin: '0 0 8px 0' }}>Daily Practice Session</h3>
            <p style={{ fontSize: '14px', color: 'var(--text-secondary)', marginBottom: '16px' }}>
              Assemble a dynamic, time-budgeted review session mixed across vocab, kanji, and grammar.
            </p>
            <div style={{ display: 'flex', alignItems: 'center', gap: '16px' }}>
              <div style={{ display: 'flex', flexDirection: 'column' }}>
                <span style={{ fontSize: '12px', color: 'var(--text-muted)' }}>Session Budget</span>
                <select 
                  className="input-field" 
                  style={{ width: '120px', marginBottom: 0, padding: '8px 12px' }}
                  value={sessionBudget}
                  onChange={(e) => setSessionBudget(parseInt(e.target.value, 10))}
                >
                  <option value={15}>15 Min</option>
                  <option value={20}>20 Min</option>
                  <option value={30}>30 Min</option>
                </select>
              </div>
              <button 
                id="start-session-btn" 
                className="btn btn-primary" 
                style={{ width: 'auto', padding: '12px 24px', marginTop: '16px' }}
                onClick={() => startReviewSession()}
                disabled={loading}
              >
                {loading ? 'Starting...' : 'Start Daily Session'}
              </button>
            </div>
          </div>

          {/* Projections Card */}
          {Object.keys(projections).length > 0 && (
            <div className="domain-result-card" style={{ marginBottom: '24px', borderLeft: '4px solid var(--color-success)' }}>
              <h3 style={{ margin: '0 0 8px 0' }}>Time-to-Level Projections</h3>
              <p style={{ fontSize: '14px', color: 'var(--text-secondary)', marginBottom: '16px' }}>
                Estimated study time remaining based on active ability trajectories and mastery velocity.
              </p>
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: '16px' }}>
                {Object.entries(projections).map(([domain, data]) => {
                  const formatProjection = (val) => {
                    if (val === -1.0) return <span style={{ color: 'var(--color-success)', fontWeight: '600' }}>Achieved! 🎉</span>;
                    if (val === -2.0) return <span style={{ color: 'var(--text-muted)', fontStyle: 'italic' }}>Gathering data... ⏳</span>;
                    if (val === -3.0) return <span style={{ color: '#f59e0b', fontSize: '12px' }}>Flat/Negative pace 📈</span>;
                    return <span><strong>{val.toFixed(1)}</strong> weeks</span>;
                  };

                  const allLevels = [
                    { name: 'N5', val: data.weeks_to_n5 },
                    { name: 'N4', val: data.weeks_to_n4 },
                    { name: 'N3', val: data.weeks_to_n3 },
                    { name: 'N2', val: data.weeks_to_n2 },
                    { name: 'N1', val: data.weeks_to_n1 }
                  ];

                  // Find first level that has not been achieved
                  const activeTargetIdx = allLevels.findIndex(l => l.val !== -1.0);
                  
                  // Filter out achieved levels, keep the active target, and show future levels only if they have real projections
                  const visibleLevels = allLevels.filter((l, idx) => {
                    if (l.val === -1.0) return false;
                    if (idx === activeTargetIdx) return true;
                    return l.val > 0;
                  });

                  return (
                    <div key={domain} style={{ fontSize: '13px', background: 'rgba(255,255,255,0.02)', padding: '12px', borderRadius: '8px', border: '1px solid var(--border)' }}>
                      <strong style={{ textTransform: 'capitalize', fontSize: '14px', display: 'block', marginBottom: '8px', borderBottom: '1px solid rgba(255,255,255,0.05)', paddingBottom: '4px' }}>{domain}</strong>
                      <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
                        {visibleLevels.length > 0 ? visibleLevels.map(l => (
                          <div key={l.name} style={{ display: 'flex', justifyContent: 'space-between' }}>
                            <span style={{ color: 'var(--text-secondary)' }}>Pace to {l.name}:</span>
                            {formatProjection(l.val)}
                          </div>
                        )) : (
                          <div style={{ color: 'var(--color-success)', fontWeight: '600', textAlign: 'center', padding: '4px 0' }}>
                            All Levels Achieved! 🏆
                          </div>
                        )}
                      </div>
                      <div style={{ color: 'var(--text-muted)', fontSize: '11px', marginTop: '8px', paddingTop: '4px', borderTop: '1px dotted rgba(255,255,255,0.05)' }}>
                        Velocity: {data.weekly_mastery_velocity.toFixed(1)} items/wk
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>
          )}

          {/* Mock Exams Card */}
          <div className="domain-result-card" style={{ marginBottom: '24px', borderLeft: '4px solid #3b82f6' }}>
            <h3 style={{ margin: '0 0 8px 0' }}>JLPT Mock Examination</h3>
            <p style={{ fontSize: '14px', color: 'var(--text-secondary)', marginBottom: '16px' }}>
              Take a timed, 30-question diagnostic mock exam to validate your exam readiness.
            </p>
            <div style={{ display: 'flex', alignItems: 'center', gap: '16px' }}>
              <div style={{ display: 'flex', flexDirection: 'column' }}>
                <span style={{ fontSize: '12px', color: 'var(--text-muted)' }}>Target Level</span>
                <select 
                  className="input-field" 
                  style={{ width: '120px', marginBottom: 0, padding: '8px 12px' }}
                  value={mockLevel}
                  onChange={(e) => setMockLevel(e.target.value)}
                >
                  <option value="N5">N5 Mock</option>
                  <option value="N4">N4 Mock</option>
                  <option value="N3">N3 Mock</option>
                  <option value="N2">N2 Mock</option>
                </select>
              </div>
              <button 
                id="start-mock-btn" 
                className="btn btn-primary" 
                style={{ width: 'auto', padding: '12px 24px', marginTop: '16px', background: '#3b82f6' }}
                onClick={assembleMockExam}
                disabled={loading}
              >
                {loading ? 'Assembling...' : 'Start Mock Exam'}
              </button>
            </div>
          </div>

          {/* Listening Comprehension Card */}
          <div className="domain-result-card" style={{ marginBottom: '24px', borderLeft: '4px solid #f43f5e' }}>
            <h3 style={{ margin: '0 0 8px 0' }}>🎧 Listening Comprehension Practice</h3>
            <p style={{ fontSize: '14px', color: 'var(--text-secondary)', marginBottom: '16px' }}>
              Listen to native Japanese speech samples and select the vocabulary words you heard.
            </p>
            <div style={{ display: 'flex', alignItems: 'center', gap: '16px' }}>
              <div style={{ display: 'flex', flexDirection: 'column' }}>
                <span style={{ fontSize: '12px', color: 'var(--text-muted)' }}>Target Level</span>
                <select 
                  className="input-field" 
                  style={{ width: '120px', marginBottom: 0, padding: '8px 12px' }}
                  value={listeningLevel}
                  onChange={(e) => setListeningLevel(e.target.value)}
                >
                  <option value="N5">N5 Listening</option>
                  <option value="N4">N4 Listening</option>
                  <option value="N3">N3 Listening</option>
                  <option value="N2">N2 Listening</option>
                </select>
              </div>
              <button 
                className="btn btn-primary" 
                style={{ width: 'auto', padding: '12px 24px', marginTop: '16px', background: '#f43f5e', border: 'none' }}
                onClick={() => {
                  setScreen('LISTENING_PRACTICE');
                  loadNextListeningItem(listeningLevel);
                }}
              >
                Start Listening Practice
              </button>
            </div>
          </div>

          {/* Domain progress indicators */}
          <h3 style={{ margin: '24px 0 12px 0' }}>Domain Progress</h3>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: '16px' }}>
            {Object.entries(dashboardStats).map(([domain, data]) => (
              <div key={domain} className="domain-result-card">
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '12px' }}>
                  <span className="domain-name" style={{ fontSize: '16px' }}>{domain}</span>
                  <span className="domain-level" style={{ padding: '2px 6px', fontSize: '11px' }}>
                    {data.due_today} due
                  </span>
                </div>
                <div style={{ fontSize: '13px', color: 'var(--text-secondary)' }}>
                  Mastered: <strong>{data.mastered_count}</strong> / {data.total_items}
                </div>
                <div style={{ fontSize: '13px', color: 'var(--text-secondary)', marginBottom: '12px' }}>
                  Learning: <strong>{data.learning_count}</strong>
                </div>
                <button 
                  className="btn" 
                  style={{ padding: '8px 12px', fontSize: '13px', background: 'rgba(255,255,255,0.04)' }}
                  onClick={() => startReviewSession(domain)}
                  disabled={data.due_today === 0}
                >
                  Review
                </button>
              </div>
            ))}
          </div>

          {/* Progress Explorer */}
          <h3 style={{ margin: '36px 0 12px 0' }}>Progress Explorer</h3>
          <div className="domain-result-card">
            <div style={{ display: 'flex', gap: '12px', flexWrap: 'wrap', marginBottom: '16px' }}>
              <select className="input-field" style={{ flex: '1', minWidth: '120px', marginBottom: 0 }} value={explorerDomain} onChange={(e) => setExplorerDomain(e.target.value)}>
                <option value="kana">Kana (Hiragana/Katakana)</option>
                <option value="vocab">Vocabulary</option>
                <option value="kanji">Kanji</option>
                <option value="grammar">Grammar</option>
              </select>
              <select className="input-field" style={{ flex: '1', minWidth: '120px', marginBottom: 0 }} value={explorerStatus} onChange={(e) => setExplorerStatus(e.target.value)}>
                <option value="learning">Learning</option>
                <option value="mastered">Mastered</option>
              </select>
              <select className="input-field" style={{ flex: '1', minWidth: '120px', marginBottom: 0 }} value={explorerLevel} onChange={(e) => setExplorerLevel(e.target.value)}>
                <option value="">All Levels</option>
                <option value="N5">N5</option>
                <option value="N4">N4</option>
                <option value="N3">N3</option>
                <option value="N2">N2</option>
              </select>
            </div>

            <input 
              type="text" 
              className="input-field" 
              placeholder="Search items..." 
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
            />

            <div style={{ maxHeight: '250px', overflowY: 'auto', border: '1px solid var(--border)', borderRadius: '8px' }}>
              {filteredExplorerItems.length === 0 ? (
                <div style={{ padding: '16px', color: 'var(--text-muted)', textAlign: 'center' }}>No items found.</div>
              ) : (
                <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '14px', textAlign: 'left' }}>
                  <thead>
                    <tr style={{ borderBottom: '1px solid var(--border)', background: 'rgba(255,255,255,0.02)' }}>
                      <th style={{ padding: '10px 16px' }}>Content</th>
                      <th style={{ padding: '10px 16px' }}>Level</th>
                      <th style={{ padding: '10px 16px' }}>SRS Reps</th>
                    </tr>
                  </thead>
                  <tbody>
                    {filteredExplorerItems.map((item, idx) => (
                      <tr key={idx} style={{ borderBottom: '1px solid var(--border)' }}>
                        <td style={{ padding: '10px 16px' }}>{item.content.question}</td>
                        <td style={{ padding: '10px 16px' }}>{item.jlpt_level}</td>
                        <td style={{ padding: '10px 16px' }}>{item.repetitions}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          </div>
        </section>
      )}

      {screen === 'SRS_REVIEW' && reviewQueue[currentReviewIdx] && (
        <section id="srs-review-screen" className="animate-fade-in">
          <div className="split-container">
            <div className="quiz-left-panel">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px' }}>
                <span style={{ fontSize: '13px', background: 'rgba(139,92,246,0.1)', color: 'var(--color-accent)', padding: '4px 8px', borderRadius: '6px', fontWeight: 600 }}>
                  {reviewQueue[currentReviewIdx].domain.toUpperCase()} Review
                </span>
                <span style={{ fontSize: '14px', fontFamily: 'monospace', color: 'var(--color-error)', fontWeight: 600 }}>
                  ⏱️ {Math.floor(sessionTimeLeft / 60)}:{(sessionTimeLeft % 60).toString().padStart(2, '0')}
                </span>
              </div>

              <div className="progress-container" style={{ marginBottom: '32px' }}>
                <div className="progress-track" style={{ height: '6px' }}>
                  <div 
                    className="progress-fill" 
                    style={{ width: `${((currentReviewIdx + 1) / reviewQueue.length) * 100}%` }}
                  ></div>
                </div>
              </div>

              <h2 style={{ fontSize: '24px', lineHeight: '1.4', marginBottom: '30px' }}>
                {reviewQueue[currentReviewIdx].content.question}
              </h2>

              <div className="choice-list">
                {[...reviewQueue[currentReviewIdx].content.choices, "Don't know / 分からない"].map((choice, idx) => {
                  let btnClass = '';
                  if (srsSelectedIdx !== null) {
                    if (idx === reviewQueue[currentReviewIdx].content.correct_index) {
                      btnClass = 'correct';
                    } else if (idx === srsSelectedIdx) {
                      btnClass = idx === reviewQueue[currentReviewIdx].content.choices.length ? 'neutral' : 'incorrect';
                    } else {
                      btnClass = 'disabled';
                    }
                  }
                  return (
                    <button
                      key={idx}
                      className={`choice-btn ${btnClass}`}
                      onClick={() => submitSRSAnswer(idx)}
                      disabled={srsSelectedIdx !== null}
                    >
                      {choice}
                    </button>
                  );
                })}
              </div>

              {srsFeedback && (
                <div className="animate-fade-in" style={{ marginTop: '24px', display: 'flex', flexDirection: 'column', gap: '16px' }}>
                  <div className={`feedback-box ${
                    srsFeedback.correct ? 'feedback-success' : 
                    srsSelectedIdx === 4 ? 'feedback-neutral' : 'feedback-error'
                  }`}>
                    {srsFeedback.correct ? '✓ Correct! Repetitions increased.' : 
                     srsSelectedIdx === 4 ? '❔ Marked as unknown. Item scheduled for review.' : '✗ Incorrect. Item scheduled for sooner review.'}
                  </div>
                  <div style={{ display: 'flex', gap: '12px' }}>
                    <button className="btn btn-primary" style={{ margin: 0 }} onClick={nextSRSItem}>
                      Next Item
                    </button>
                    <button className="btn" style={{ background: 'rgba(15,23,42,0.05)', width: 'auto', margin: 0 }} onClick={finishSRSSession}>
                      Stop Session
                    </button>
                    {!agentExplanation && !agentLoading && (
                      <button 
                        className="btn" 
                        style={{ background: 'var(--gradient-accent)', color: '#ffffff', border: 'none', padding: '12px 20px', borderRadius: '8px', fontWeight: '600', cursor: 'pointer', margin: 0 }}
                        onClick={() => {
                          const item = reviewQueue[currentReviewIdx];
                          const qText = item.content.question;
                          const choices = item.content.choices.join(', ');
                          const corrIdx = item.content.correct_index;
                          const userSel = srsSelectedIdx;
                          const prompt = `Explain the following Japanese ${item.domain} question: "${qText}".
The choices are: [${choices}].
The correct choice is index ${corrIdx} (which is "${item.content.choices[corrIdx]}").
The user chose index ${userSel} (which is "${userSel === 4 ? "Don't know / 分からない" : item.content.choices[userSel]}").
Please break down the vocabulary, kanji, grammar rules, and particle usage to help the student understand. Also provide a simple mnemonic rule to remember this. Keep the tone encouraging.`;
                          askAgent(prompt);
                        }}
                      >
                        🎓 Ask Sensei (AI)
                      </button>
                    )}
                  </div>
                </div>
              )}
            </div>

            {(agentLoading || agentExplanation) && (
              <div className="quiz-right-panel">
                {agentLoading && (
                  <div className="agent-loading-box">
                    <div className="spinner" style={{ width: '20px', height: '20px', border: '2px solid rgba(15,23,42,0.1)', borderTop: '2px solid var(--color-accent)', borderRadius: '50%', animation: 'spin 1s linear infinite' }}></div>
                    <span>Consulting the JLPT Specialist Agents...</span>
                  </div>
                )}

                {agentExplanation && (
                  <div className="agent-explanation-box animate-fade-in">
                    <h4 style={{ margin: '0 0 12px 0', color: 'var(--color-accent)', display: 'flex', alignItems: 'center', gap: '8px', fontSize: '15px', fontWeight: 600 }}>🎓 Study Sensei Explanation</h4>
                    <div>{renderMarkdown(agentExplanation)}</div>
                  </div>
                )}
              </div>
            )}
          </div>
        </section>
      )}

      {screen === 'MOCK_EXAM' && mockQueue[currentMockIdx] && (
        <section id="mock-exam-screen" className="animate-fade-in" style={{ paddingBottom: '32px' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px' }}>
            <span style={{ fontSize: '13px', background: 'rgba(59,130,246,0.1)', color: '#93c5fd', padding: '4px 8px', borderRadius: '6px', fontWeight: 600 }}>
              {mockLevel} Mock Exam ({mockQueue[currentMockIdx].domain.toUpperCase()})
            </span>
            <span style={{ fontSize: '14px', fontFamily: 'monospace', color: '#fca5a5', fontWeight: 600 }}>
              ⏱️ {Math.floor(mockTimeLeft / 60)}:{(mockTimeLeft % 60).toString().padStart(2, '0')}
            </span>
          </div>

          <div className="progress-container" style={{ marginBottom: '32px' }}>
            <div className="progress-track" style={{ height: '6px' }}>
              <div 
                className="progress-fill" 
                style={{ width: `${((currentMockIdx + 1) / mockQueue.length) * 100}%` }}
              ></div>
            </div>
          </div>

          <h2 style={{ fontSize: '24px', lineHeight: '1.4', marginBottom: '30px' }}>
            {mockQueue[currentMockIdx].content.question}
          </h2>

          <div className="choice-list">
            {[...mockQueue[currentMockIdx].content.choices, "Don't know / 分からない"].map((choice, idx) => {
              let btnClass = '';
              if (mockSelectedIdx !== null) {
                if (idx === mockQueue[currentMockIdx].content.correct_index) {
                  btnClass = 'correct';
                } else if (idx === mockSelectedIdx) {
                  btnClass = idx === mockQueue[currentMockIdx].content.choices.length ? 'neutral' : 'incorrect';
                } else {
                  btnClass = 'disabled';
                }
              }
              return (
                <button
                  key={idx}
                  className={`choice-btn ${btnClass}`}
                  onClick={() => selectMockAnswer(idx)}
                  disabled={mockSelectedIdx !== null}
                >
                  {choice}
                </button>
              );
            })}
          </div>

          {mockSelectedIdx !== null && (
            <div className="animate-fade-in" style={{ marginTop: '24px' }}>
              <button className="btn btn-primary" onClick={nextMockItem}>
                Next Question
              </button>
            </div>
          )}
        </section>
      )}

      {screen === 'MOCK_RESULTS' && (
        <section id="mock-results-screen" className="animate-fade-in">
          <h1>Exam Finished!</h1>
          <p className="subtitle">Here is your performance breakdown on the mock exam.</p>

          <div className="domain-results-grid">
            <div className="domain-result-card" style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
              <h3>Overall Score</h3>
              <div style={{ fontSize: '36px', fontWeight: 700, color: 'var(--color-success)' }}>
                {mockAnswers.filter(a => a.correct).length} / {mockQueue.length} Correct
              </div>
              <p style={{ color: 'var(--text-secondary)' }}>
                Your incorrect items have been queued in your daily SRS review tracker for reinforced practice.
              </p>
            </div>
          </div>

          <button className="btn btn-primary" style={{ marginTop: '32px' }} onClick={() => setScreen('DASHBOARD')}>
            Return to Dashboard
          </button>
        </section>
      )}

      {screen === 'LISTENING_PRACTICE' && (
        <section id="listening-screen" className="animate-fade-in" style={{ width: '100%' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '24px' }}>
            <button className="btn" style={{ width: 'auto', padding: '8px 16px', background: 'rgba(255,255,255,0.05)' }} onClick={() => setScreen('DASHBOARD')}>
              ← Back to Dashboard
            </button>
            <span style={{ fontSize: '14px', color: 'var(--text-secondary)' }}>
              Listening Practice • <strong>{listeningLevel}</strong>
            </span>
          </div>

          <h2 style={{ marginBottom: '8px' }}>🎧 Audio Comprehension</h2>
          <p className="subtitle" style={{ marginBottom: '24px' }}>Listen to the speech sample and click all the Japanese words you can hear.</p>

          {error && (
            <div style={{ textAlign: 'center', padding: '30px', background: 'rgba(239, 68, 68, 0.05)', borderRadius: '12px', border: '1px solid rgba(239, 68, 68, 0.15)', marginBottom: '20px' }}>
              <p style={{ color: '#ef4444', marginBottom: '16px', fontSize: '14px' }}>{error}</p>
              <button 
                className="btn btn-primary" 
                style={{ width: 'auto', background: '#f43f5e', border: 'none' }}
                onClick={async () => {
                  setLoading(true);
                  setError(null);
                  try {
                    const res = await fetch(`http://localhost:8080/listening/download`, {
                      method: 'POST',
                      headers: { 'Content-Type': 'application/json' },
                      body: JSON.stringify({ level: listeningLevel })
                    });
                    if (res.ok) {
                      loadNextListeningItem(listeningLevel);
                    } else {
                      const errTxt = await res.text();
                      setError(errTxt || 'Package download failed');
                    }
                  } catch (err) {
                    setError('Failed to trigger background package download.');
                  } finally {
                    setLoading(false);
                  }
                }}
                disabled={loading}
              >
                {loading ? 'Downloading...' : `Download & Install ${listeningLevel} Audio Pack (Free)`}
              </button>
            </div>
          )}

          {listeningItem && (
            <div className="split-container">
              {/* Left Panel: Audio Player and Choices */}
              <div className="quiz-left-panel">
                <div className="domain-result-card" style={{ marginBottom: '20px', padding: '24px', textAlign: 'center' }}>
                  <audio 
                    controls 
                    src={`http://localhost:8080/${listeningItem.audio_path}`} 
                    style={{ width: '100%', marginBottom: '12px' }} 
                  />
                  <span style={{ fontSize: '12px', color: 'var(--text-muted)' }}>Click Play to listen to the recording</span>
                </div>

                <h4 style={{ margin: '20px 0 10px 0' }}>Select the words spoken in the audio:</h4>
                
                <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, 1fr)', gap: '10px', marginTop: '12px' }}>
                  {listeningItem.choices.map((word, idx) => {
                    const isSelected = selectedListeningWords.includes(word);
                    const isCorrect = listeningItem.answers.includes(word);
                    
                    let btnStyle = {
                      padding: '12px',
                      borderRadius: '8px',
                      border: '1px solid var(--border)',
                      background: isSelected ? 'rgba(99, 102, 241, 0.15)' : 'rgba(255,255,255,0.02)',
                      borderColor: isSelected ? 'var(--color-primary)' : 'var(--border)',
                      color: '#ffffff',
                      cursor: 'pointer',
                      fontSize: '14px',
                      fontWeight: '500',
                      transition: 'all 0.2s ease',
                      textAlign: 'center'
                    };

                    if (listeningSubmitted) {
                      if (isCorrect) {
                        btnStyle.background = 'rgba(16, 185, 129, 0.15)';
                        btnStyle.borderColor = 'var(--color-success)';
                        btnStyle.color = '#10b981';
                      } else if (isSelected) {
                        btnStyle.background = 'rgba(239, 68, 68, 0.15)';
                        btnStyle.borderColor = 'var(--color-error)';
                        btnStyle.color = '#ef4444';
                      } else {
                        btnStyle.opacity = 0.5;
                        btnStyle.cursor = 'not-allowed';
                      }
                    }

                    return (
                      <button
                        key={idx}
                        style={btnStyle}
                        onClick={() => {
                          if (listeningSubmitted) return;
                          if (isSelected) {
                            setSelectedListeningWords(prev => prev.filter(w => w !== word));
                          } else {
                            setSelectedListeningWords(prev => [...prev, word]);
                          }
                        }}
                      >
                        {word}
                      </button>
                    );
                  })}
                </div>

                {!listeningSubmitted ? (
                  <div style={{ display: 'flex', gap: '10px', marginTop: '24px' }}>
                    <button 
                      className="btn btn-primary" 
                      style={{ flex: 1, margin: 0 }} 
                      disabled={selectedListeningWords.length === 0}
                      onClick={() => setListeningSubmitted(true)}
                    >
                      Submit Choices
                    </button>
                    <button
                      className="btn"
                      style={{ background: 'rgba(239, 68, 68, 0.08)', color: '#ef4444', border: '1px solid rgba(239, 68, 68, 0.2)', margin: 0, width: 'auto', padding: '0 16px' }}
                      onClick={() => {
                        setListeningSubmitted(true);
                        askSenseiForListeningHelp(listeningItem.transcript);
                      }}
                    >
                      ❓ Don't Know / Ask Sensei
                    </button>
                  </div>
                ) : (
                  <button 
                    className="btn btn-primary" 
                    style={{ marginTop: '24px' }} 
                    onClick={() => loadNextListeningItem(listeningLevel)}
                  >
                    Next Audio Clip
                  </button>
                )}
              </div>

              {/* Right Panel: Transcription, Explanations, Actions */}
              <div className="quiz-right-panel">
                {listeningSubmitted ? (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
                    <div className="domain-result-card" style={{ borderLeft: '4px solid var(--color-success)' }}>
                      <h4 style={{ margin: '0 0 8px 0' }}>Correct Transcription</h4>
                      <p style={{ fontSize: '20px', fontWeight: '600', margin: '8px 0' }}>{listeningItem.transcript}</p>
                      <p style={{ fontSize: '13px', color: 'var(--text-secondary)', fontStyle: 'italic', margin: 0 }}>
                        "{listeningItem.translation}"
                      </p>
                    </div>

                    <div className="domain-result-card">
                      <h4 style={{ margin: '0 0 10px 0' }}>Spoken Vocabulary Meanings</h4>
                      <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                        {listeningItem.meanings.map((m, idx) => (
                          <div key={idx} style={{ fontSize: '13px', borderBottom: '1px solid rgba(255,255,255,0.05)', paddingBottom: '6px' }}>
                            📖 {m}
                          </div>
                        ))}
                      </div>
                    </div>

                    {listeningFeedback && (
                      <div className="feedback-box feedback-success">{listeningFeedback}</div>
                    )}

                    <button 
                      className="btn" 
                      style={{ background: 'var(--gradient-accent)', color: '#ffffff', border: 'none', margin: 0 }}
                      onClick={importListeningWords}
                    >
                      💡 Import Words to SRS Queue
                    </button>

                    <button
                      className="btn"
                      style={{ background: 'rgba(59, 130, 246, 0.12)', color: '#60a5fa', border: '1px solid rgba(59, 130, 246, 0.25)', margin: 0 }}
                      onClick={() => askSenseiForListeningHelp(listeningItem.transcript)}
                    >
                      💬 Ask Sensei to Explain Grammar & Meanings
                    </button>
                  </div>
                ) : (
                  <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', height: '100%', color: 'var(--text-muted)', textAlign: 'center', padding: '20px' }}>
                    <span>🎧 Play the audio and select the words to reveal the transcripts, translations, meanings, and study card imports!</span>
                  </div>
                )}
              </div>
            </div>
          )}
        </section>
      )}

      {/* Study Sensei Chat Floating Button */}
      <button 
        onClick={() => setChatOpen(true)}
        style={{
          position: 'fixed',
          bottom: '24px',
          right: '24px',
          background: 'linear-gradient(135deg, #2563eb, #1d4ed8)',
          color: '#ffffff',
          border: 'none',
          borderRadius: '50%',
          width: '60px',
          height: '60px',
          fontSize: '24px',
          cursor: 'pointer',
          boxShadow: '0 8px 24px rgba(37, 99, 235, 0.4)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          zIndex: 999,
          transition: 'transform 0.2s ease',
        }}
        onMouseEnter={(e) => e.currentTarget.style.transform = 'scale(1.08)'}
        onMouseLeave={(e) => e.currentTarget.style.transform = 'scale(1)'}
      >
        💬
      </button>

      {/* Study Sensei Chat Drawer Overlay */}
      {chatOpen && (
        <div style={{
          position: 'fixed',
          top: 0,
          right: 0,
          width: '380px',
          height: '100%',
          background: 'var(--bg-main)',
          borderLeft: '1px solid var(--border)',
          boxShadow: '-8px 0 32px rgba(0, 0, 0, 0.5)',
          zIndex: 1000,
          display: 'flex',
          flexDirection: 'column',
          textAlign: 'left'
        }}>
          {/* Drawer Header */}
          <div style={{
            padding: '16px',
            borderBottom: '1px solid rgba(255, 255, 255, 0.08)',
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
            background: 'rgba(30, 41, 59, 0.5)'
          }}>
            <h3 style={{ margin: 0, fontSize: '18px', color: '#60a5fa', display: 'flex', alignItems: 'center', gap: '8px' }}>
              🎓 Study Sensei Chat
            </h3>
            <button 
              onClick={() => setChatOpen(false)}
              style={{
                background: 'transparent',
                border: 'none',
                color: '#94a3b8',
                fontSize: '24px',
                cursor: 'pointer',
                lineHeight: 1
              }}
            >
              &times;
            </button>
          </div>

          {/* Message Area */}
          <div style={{
            flex: 1,
            padding: '16px',
            overflowY: 'auto',
            display: 'flex',
            flexDirection: 'column',
            gap: '12px'
          }}>
            {chatMessages.length === 0 ? (
              <div style={{
                textAlign: 'center',
                color: '#64748b',
                fontSize: '13px',
                marginTop: '40px',
                padding: '0 24px',
                lineHeight: '1.6'
              }}>
                💡 Ask me anything about JLPT grammar particles, kanji meanings, vocabulary, or request custom mnemonic suggestions!
              </div>
            ) : (
              chatMessages.map((msg, idx) => (
                <div 
                  key={idx} 
                  style={{
                    alignSelf: msg.role === 'user' ? 'flex-end' : 'flex-start',
                    background: msg.role === 'user' ? '#2563eb' : 'rgba(255, 255, 255, 0.04)',
                    color: '#ffffff',
                    padding: '10px 14px',
                    borderRadius: '12px',
                    borderTopRightRadius: msg.role === 'user' ? '2px' : '12px',
                    borderTopLeftRadius: msg.role === 'user' ? '12px' : '2px',
                    maxWidth: '85%',
                    fontSize: '13px',
                    lineHeight: '1.5',
                    whiteSpace: 'pre-wrap',
                    boxShadow: '0 2px 8px rgba(0,0,0,0.15)'
                  }}
                >
                  {renderMarkdown(msg.parts[0].text)}
                </div>
              ))
            )}
            {agentLoading && (
              <div style={{
                alignSelf: 'flex-start',
                background: 'rgba(255, 255, 255, 0.04)',
                padding: '12px',
                borderRadius: '12px',
                color: '#93c5fd',
                fontSize: '13px',
                display: 'flex',
                alignItems: 'center',
                gap: '8px'
              }}>
                <div className="spinner" style={{
                  width: '14px',
                  height: '14px',
                  border: '2px solid rgba(255,255,255,0.1)',
                  borderTop: '2px solid #3b82f6',
                  borderRadius: '50%',
                  animation: 'spin 1s linear infinite'
                }}></div>
                Thinking...
              </div>
            )}
          </div>

          {/* Input Area */}
          <form 
            onSubmit={async (e) => {
              e.preventDefault();
              const inputField = e.currentTarget.elements.chatInput;
              const text = inputField.value.trim();
              if (!text) return;
              inputField.value = '';

              const userMsg = { role: 'user', parts: [{ text }] };
              setChatMessages(prev => [...prev, userMsg]);
              setAgentLoading(true);

              const sessionId = getAgentSessionId();
              try {
                await fetch(`${AGENT_BASE}/apps/app/users/default-user/sessions`, {
                  method: 'POST',
                  headers: { 'Content-Type': 'application/json' },
                  body: JSON.stringify({ sessionId })
                });

                const runRes = await fetch(`${AGENT_BASE}/run`, {
                  method: 'POST',
                  headers: { 'Content-Type': 'application/json' },
                  body: JSON.stringify({
                    appName: 'app',
                    userId: 'default-user',
                    sessionId,
                    newMessage: userMsg
                  })
                });

                if (runRes.ok) {
                  const data = await runRes.json();
                  const modelTurn = [...data].reverse().find(turn => turn.content && turn.content.role === 'model');
                  if (modelTurn && modelTurn.content && modelTurn.content.parts) {
                    const replyText = modelTurn.content.parts.find(p => p.text)?.text;
                    setChatMessages(prev => [...prev, { role: 'model', parts: [{ text: replyText || 'No reply.' }] }]);
                  }
                }
              } catch (err) {
                console.error(err);
                setChatMessages(prev => [...prev, { role: 'model', parts: [{ text: 'Sensei is offline. Make sure the agent API server is running on port 8081.' }] }]);
              } finally {
                setAgentLoading(false);
              }
            }}
            style={{
              padding: '12px',
              borderTop: '1px solid var(--border)',
              background: 'var(--bg-card)',
              display: 'flex',
              gap: '8px'
            }}
          >
            <input 
              name="chatInput"
              placeholder="Type your question..."
              className="input-field"
              style={{ margin: 0, flex: 1, padding: '10px 14px', borderRadius: '8px', fontSize: '13px' }}
              disabled={agentLoading}
              autoComplete="off"
            />
            <button 
              type="submit" 
              className="btn btn-primary" 
              style={{ width: 'auto', padding: '10px 16px', borderRadius: '8px', margin: 0 }}
              disabled={agentLoading}
            >
              Send
            </button>
          </form>
        </div>
      )}
    </main>
  );
}
