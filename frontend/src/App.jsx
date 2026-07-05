import React, { useState } from 'react';

const API_BASE = 'http://localhost:8080';

export default function App() {
  const [screen, setScreen] = useState('LANDING'); // LANDING, TESTING, TRANSITION, RESULTS
  const [expectedLevel, setExpectedLevel] = useState('N4');
  const [apiToken, setApiToken] = useState('');
  
  // Test session state
  const [sessionId, setSessionId] = useState(null);
  const [currentDomain, setCurrentDomain] = useState('vocab');
  const [currentItem, setCurrentItem] = useState(null);
  const [itemsAdministered, setItemsAdministered] = useState(0);
  
  // Selection/Answer state
  const [selectedIdx, setSelectedIdx] = useState(null);
  const [answerResult, setAnswerResult] = useState(null); // { correct: bool, domainFinished: bool, nextDomain: string, nextItem: object, finishedAll: bool }
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  // Results state
  const [resultsData, setResultsData] = useState(null);

  const getHeaders = () => {
    const headers = { 'Content-Type': 'application/json' };
    if (apiToken) {
      headers['Authorization'] = `Bearer ${apiToken}`;
    }
    return headers;
  };

  const startTest = async () => {
    setLoading(true);
    setError('');
    try {
      const res = await fetch(`${API_BASE}/placement/start`, {
        method: 'POST',
        headers: getHeaders(),
        body: JSON.stringify({ expected_level: expectedLevel })
      });

      if (!res.ok) {
        throw new Error(await res.text() || 'Failed to start placement session');
      }

      const data = await res.json();
      setSessionId(data.session_id);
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
    if (selectedIdx !== null) return; // prevent multiple submissions
    setSelectedIdx(choiceIdx);
    setLoading(true);
    setError('');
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

      if (!res.ok) {
        throw new Error(await res.text() || 'Failed to submit answer');
      }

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

    if (answerResult.finished_all) {
      fetchResults();
    } else if (answerResult.domain_finished) {
      // Transition screen to next domain
      setCurrentDomain(answerResult.next_domain);
      setCurrentItem(answerResult.next_item);
      setItemsAdministered(1);
      setSelectedIdx(null);
      setAnswerResult(null);
      setScreen('TRANSITION');
    } else {
      // Continue testing current domain
      setCurrentItem(answerResult.next_item);
      setItemsAdministered(prev => prev + 1);
      setSelectedIdx(null);
      setAnswerResult(null);
    }
  };

  const fetchResults = async () => {
    setLoading(true);
    setError('');
    try {
      const res = await fetch(`${API_BASE}/placement/${sessionId}/result`, {
        method: 'GET',
        headers: getHeaders()
      });

      if (!res.ok) {
        throw new Error(await res.text() || 'Failed to fetch results');
      }

      const data = await res.json();
      setResultsData(data);
      setScreen('RESULTS');
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  // Convert theta to percentage on axis of -4.0 to 4.0
  const getThetaPercentage = (theta) => {
    const min = -4.0;
    const max = 4.0;
    const percentage = ((theta - min) / (max - min)) * 100;
    return Math.max(0, Math.min(100, percentage));
  };

  return (
    <main className="app-card animate-fade-in">
      {screen === 'LANDING' && (
        <section id="landing-screen">
          <h1 id="landing-title">JLPT Placement Test</h1>
          <p className="subtitle">Evaluate your Japanese ability instantly across Vocab, Kanji, and Grammar</p>

          {error && <div className="feedback-box feedback-error" role="alert">{error}</div>}

          <div style={{ display: 'grid', gap: '20px' }}>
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
                Your Expected Level (Prior Guess)
              </label>
              <select 
                id="level-select"
                className="input-field"
                value={expectedLevel}
                onChange={(e) => setExpectedLevel(e.target.value)}
              >
                <option value="N5">N5 (Basic/Beginner)</option>
                <option value="N4">N4 (Lower Intermediate)</option>
                <option value="N3">N3 (Intermediate)</option>
                <option value="N2">N2 (Advanced)</option>
              </select>
            </div>

            <button 
              id="start-btn"
              className="btn btn-primary" 
              onClick={startTest}
              disabled={loading}
            >
              {loading ? 'Initializing...' : 'Begin Placement Test'}
            </button>
          </div>
        </section>
      )}

      {screen === 'TESTING' && currentItem && (
        <section id="quiz-screen">
          <div className="progress-container">
            <div className="progress-header">
              <span style={{ textTransform: 'capitalize', fontWeight: 600 }}>{currentDomain} Domain</span>
              <span>Question {itemsAdministered} of 15 max</span>
            </div>
            <div className="progress-track">
              <div 
                className="progress-fill" 
                style={{ width: `${(itemsAdministered / 15) * 100}%` }}
              ></div>
            </div>
          </div>

          <h2 id="question-text" style={{ fontSize: '24px', lineHeight: '1.4', margin: '30px 0' }}>
            {currentItem.content.question}
          </h2>

          <div className="choice-list">
            {currentItem.content.choices.map((choice, idx) => {
              let btnClass = '';
              if (selectedIdx !== null) {
                if (idx === currentItem.content.correct_index) {
                  btnClass = 'correct';
                } else if (idx === selectedIdx) {
                  btnClass = 'incorrect';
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

          {error && <div className="feedback-box feedback-error" role="alert">{error}</div>}

          {answerResult && (
            <div className="animate-fade-in" style={{ marginTop: '24px' }}>
              <div className={`feedback-box ${answerResult.correct ? 'feedback-success' : 'feedback-error'}`}>
                {answerResult.correct ? '✓ Correct Answer!' : '✗ Incorrect Answer.'}
              </div>
              <button 
                id="next-btn"
                className="btn btn-primary" 
                style={{ marginTop: '16px' }}
                onClick={proceedNext}
              >
                {answerResult.finished_all ? 'View Results' : 'Next'}
              </button>
            </div>
          )}
        </section>
      )}

      {screen === 'TRANSITION' && (
        <section id="transition-screen">
          <h1>Section Completed!</h1>
          <p className="subtitle" style={{ marginBottom: '40px' }}>
            We've gathered enough responses to place you in the <strong>{currentDomain === 'kanji' ? 'Vocab' : 'Kanji'}</strong> section. Let's move on to the <strong>{currentDomain}</strong> section.
          </p>

          <button 
            id="continue-btn"
            className="btn btn-primary" 
            onClick={() => setScreen('TESTING')}
          >
            Start {currentDomain} Section
          </button>
        </section>
      )}

      {screen === 'RESULTS' && resultsData && (
        <section id="results-screen">
          <h1 id="results-title">Your Placement Results</h1>
          <p className="subtitle">Adaptive statistical estimates of your language abilities</p>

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
                      <span>N5 (-2.0)</span>
                      <span>N4 (-1.0)</span>
                      <span>N3 (0.0)</span>
                      <span>N2 (1.0)</span>
                    </div>
                    <div className="gauge-track">
                      {/* Credible Interval range */}
                      <div 
                        className="gauge-whisker"
                        style={{ left: `${lowPct}%`, width: `${whiskerWidth}%` }}
                      ></div>
                      {/* Point Estimate */}
                      <div 
                        className="gauge-point"
                        style={{ left: `${thetaPct}%` }}
                      ></div>
                    </div>
                  </div>

                  <div style={{ marginTop: '12px', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <span style={{ fontSize: '14px', color: '#9ca3af' }}>
                      Theta Estimate: <strong>{data.theta.toFixed(2)}</strong> (CI: {data.credible_interval_low.toFixed(2)} to {data.credible_interval_high.toFixed(2)})
                    </span>
                    {data.distance_to_n3 > 0 ? (
                      <span className="distance-badge">
                        Distance to N3: <strong>{data.distance_to_n3.toFixed(2)} logits</strong>
                      </span>
                    ) : (
                      <span className="distance-badge" style={{ color: '#10b981' }}>
                        N3 Capability Achieved!
                      </span>
                    )}
                  </div>
                </div>
              );
            })}
          </div>

          <button 
            id="restart-btn"
            className="btn btn-primary" 
            style={{ marginTop: '40px' }}
            onClick={() => {
              setSessionId(null);
              setCurrentItem(null);
              setAnswerResult(null);
              setSelectedIdx(null);
              setScreen('LANDING');
            }}
          >
            Take Placement Test Again
          </button>
        </section>
      )}
    </main>
  );
}
