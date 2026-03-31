import { useState, useEffect, useRef, useCallback } from 'react';
import { A2UIProvider, A2UIRenderer, useA2UIActions } from '@a2ui/react';
import * as api from './api';

function timeAgo(dateStr) {
  const d = new Date(dateStr);
  const now = Date.now();
  const diff = now - d.getTime();
  if (diff < 60000) return '刚刚';
  if (diff < 3600000) return `${Math.floor(diff / 60000)} 分钟前`;
  if (diff < 86400000) return `${Math.floor(diff / 3600000)} 小时前`;
  return d.toLocaleDateString('zh-CN');
}

/* ─── Session List Sidebar ─── */
function SessionSidebar({ sessions, activeId, onSelect, onNew, onDelete }) {
  return (
    <aside className="sidebar">
      <div className="sidebar-header">
        <h2>会话</h2>
        <button className="btn-icon" onClick={onNew} title="新建会话">
          <span className="material-symbols-outlined">add</span>
        </button>
      </div>
      <ul className="session-list">
        {sessions.map((s) => (
          <li
            key={s.id}
            className={`session-item ${s.id === activeId ? 'active' : ''}`}
            onClick={() => onSelect(s.id)}
          >
            <span className="material-symbols-outlined session-icon">chat</span>
            <div className="session-info">
              <span className="session-title">{s.title || s.id.slice(0, 8)}</span>
              <span className="session-time">{timeAgo(s.created_at)}</span>
            </div>
            <button
              className="btn-icon btn-delete"
              onClick={(e) => { e.stopPropagation(); onDelete(s.id); }}
              title="删除会话"
            >
              <span className="material-symbols-outlined">delete</span>
            </button>
          </li>
        ))}
      </ul>
    </aside>
  );
}

/* ─── Chat Panel ─── */
function ChatPanel({ sessionId, streaming, input, onInputChange, onSend, onAction, pendingInterrupt }) {
  const actions = useA2UIActions();
  const chatEndRef = useRef(null);
  const inputRef = useRef(null);

  useEffect(() => {
    chatEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  });

  useEffect(() => {
    if (!streaming) inputRef.current?.focus();
  }, [streaming]);

  const handleSubmit = (e) => {
    e.preventDefault();
    if (!input.trim() || streaming) return;
    onSend(input.trim());
  };

  const surfaceId = sessionId ? `chat-${sessionId}` : null;

  return (
    <main className="chat-panel">
      <div className="chat-messages">
        {surfaceId && (
          <A2UIRenderer surfaceId={surfaceId} fallback={null} />
        )}
        {streaming && (
          <div className="streaming-indicator">
            <div className="typing-dots">
              <span></span><span></span><span></span>
            </div>
            <span>思考中...</span>
          </div>
        )}
        <div ref={chatEndRef} />
      </div>

      {pendingInterrupt && (
        <InterruptBar pending={pendingInterrupt} sessionId={sessionId} onAction={onAction} />
      )}

      <form className="chat-input-bar" onSubmit={handleSubmit}>
        <input
          ref={inputRef}
          type="text"
          value={input}
          onChange={(e) => onInputChange(e.target.value)}
          placeholder={streaming ? '等待回复...' : '输入消息...'}
          disabled={streaming}
          className="chat-input"
        />
        <button
          type="submit"
          className="btn-send"
          disabled={!input.trim() || streaming}
        >
          <span className="material-symbols-outlined">send</span>
        </button>
      </form>
    </main>
  );
}

/* ─── Interrupt / Approval Bar ─── */
function InterruptBar({ pending, sessionId, onAction }) {
  const [textInput, setTextInput] = useState('');
  const [selectedOption, setSelectedOption] = useState('');
  const [batchAnswers, setBatchAnswers] = useState([]);

  const { type, description, question, options, batchQuestions } = pending;

  useEffect(() => {
    if (batchQuestions && batchQuestions.length > 0) {
      setBatchAnswers(batchQuestions.map(() => ({ selectedOptions: [], customOption: '', userOption: '' })));
    }
  }, [batchQuestions]);

  // approval type
  if (type !== 'follow_up') {
    return (
      <div className="interrupt-bar">
        <div className="interrupt-content">
          <span className="material-symbols-outlined interrupt-icon">gpp_maybe</span>
          <span className="interrupt-text">{description || '需要确认操作'}</span>
        </div>
        <div className="interrupt-actions">
          <button className="btn-approve" onClick={() => onAction({ approved: true })}>
            同意
          </button>
          <button className="btn-reject" onClick={() => onAction({ approved: false, reason: '用户拒绝' })}>
            拒绝
          </button>
        </div>
      </div>
    );
  }

  // single follow-up
  if (!batchQuestions || batchQuestions.length === 0) {
    return (
      <div className="interrupt-bar">
        <div className="interrupt-content">
          <span className="material-symbols-outlined interrupt-icon">help</span>
          <span className="interrupt-text">{question}</span>
        </div>
        {options && options.length > 0 && (
          <div className="interrupt-options">
            {options.map((opt) => (
              <button
                key={opt}
                className={`btn-option ${selectedOption === opt ? 'selected' : ''}`}
                onClick={() => { setSelectedOption(opt); setTextInput(''); }}
              >
                {opt}
              </button>
            ))}
          </div>
        )}
        <div className="interrupt-input-row">
          <input
            type="text"
            value={textInput}
            onChange={(e) => { setTextInput(e.target.value); setSelectedOption(''); }}
            placeholder="或输入自定义回复..."
            className="chat-input"
          />
          <button
            className="btn-send"
            disabled={!selectedOption && !textInput.trim()}
            onClick={() => {
              if (selectedOption) {
                onAction({ userOption: selectedOption, selectedOptions: [selectedOption] });
              } else {
                onAction({ userOption: textInput.trim() });
              }
              setTextInput('');
              setSelectedOption('');
            }}
          >
            <span className="material-symbols-outlined">send</span>
          </button>
        </div>
      </div>
    );
  }

  // batch follow-up
  return (
    <div className="interrupt-bar">
      <div className="interrupt-content">
        <span className="material-symbols-outlined interrupt-icon">quiz</span>
        <span className="interrupt-text">请回答以下问题</span>
      </div>
      <div className="batch-questions">
        {batchQuestions.map((bq, idx) => (
          <div key={idx} className="batch-question">
            <p className="bq-text">{bq.question}</p>
            <div className="interrupt-options">
              {(bq.options || []).map((opt) => (
                <button
                  key={opt}
                  className={`btn-option ${batchAnswers[idx]?.selectedOptions?.[0] === opt ? 'selected' : ''}`}
                  onClick={() => {
                    const updated = [...batchAnswers];
                    updated[idx] = { ...updated[idx], selectedOptions: [opt], userOption: opt };
                    setBatchAnswers(updated);
                  }}
                >
                  {opt}
                </button>
              ))}
            </div>
          </div>
        ))}
      </div>
      <button
        className="btn-approve"
        disabled={!batchAnswers.every((a) => a.userOption)}
        onClick={() => onAction({ batchAnswers })}
      >
        提交回答
      </button>
    </div>
  );
}

/* ─── Right Panel (Tasks + Skills, stacked) ─── */
function RightPanel({ sessionId }) {
  const todoSurface = sessionId ? `todos-${sessionId}` : null;
  const skillSurface = sessionId ? `skills-${sessionId}` : null;

  return (
    <aside className="right-panel">
      <div className="panel-section">
        <div className="panel-section-header">
          <span className="material-symbols-outlined">task_alt</span>
          Tasks
        </div>
        <div className="panel-section-content">
          {todoSurface ? (
            <A2UIRenderer surfaceId={todoSurface} fallback={<EmptyState icon="task_alt" text="暂无任务" />} />
          ) : (
            <EmptyState icon="chat" text="请先选择会话" />
          )}
        </div>
      </div>
      <div className="panel-divider" />
      <div className="panel-section">
        <div className="panel-section-header">
          <span className="material-symbols-outlined">psychology</span>
          Skills
        </div>
        <div className="panel-section-content">
          {skillSurface ? (
            <A2UIRenderer surfaceId={skillSurface} fallback={<EmptyState icon="psychology" text="暂无技能" />} />
          ) : (
            <EmptyState icon="chat" text="请先选择会话" />
          )}
        </div>
      </div>
    </aside>
  );
}

function EmptyState({ icon, text }) {
  return (
    <div className="empty-state">
      <span className="material-symbols-outlined">{icon}</span>
      <p>{text}</p>
    </div>
  );
}

/* ─── Main App Shell ─── */
function AppShell() {
  const actions = useA2UIActions();
  const [sessions, setSessions] = useState([]);
  const [activeId, setActiveId] = useState(null);
  const [input, setInput] = useState('');
  const [streaming, setStreaming] = useState(false);
  const [pendingInterrupt, setPendingInterrupt] = useState(null);
  const abortRef = useRef(null);

  // load sessions on mount
  useEffect(() => {
    api.listSessions().then(setSessions).catch(console.error);
  }, []);

  // check for pending interrupt when session changes or stream ends
  const checkStatus = useCallback(async (id) => {
    try {
      const status = await api.getSessionStatus(id);
      if (status.hasPendingApproval && status.pendingInterrupt) {
        setPendingInterrupt(status.pendingInterrupt);
      } else {
        setPendingInterrupt(null);
      }
    } catch {
      setPendingInterrupt(null);
    }
  }, []);

  // load render state when switching sessions
  useEffect(() => {
    if (!activeId) return;
    actions.clearSurfaces();
    api.fetchRender(activeId)
      .then((msgs) => {
        if (msgs.length > 0) actions.processMessages(msgs);
      })
      .catch(console.error);
    checkStatus(activeId);
  }, [activeId]);

  const handleNewSession = async () => {
    try {
      const { id } = await api.createSession();
      setSessions((prev) => [{ id, title: '', created_at: new Date().toISOString() }, ...prev]);
      setActiveId(id);
      setInput('');
      setPendingInterrupt(null);
    } catch (err) {
      console.error('create session failed:', err);
    }
  };

  const handleDeleteSession = async (id) => {
    try {
      await api.deleteSession(id);
      setSessions((prev) => prev.filter((s) => s.id !== id));
      if (activeId === id) {
        setActiveId(null);
        actions.clearSurfaces();
        setPendingInterrupt(null);
      }
    } catch (err) {
      console.error('delete session failed:', err);
    }
  };

  const handleSend = (message) => {
    if (!activeId || streaming) return;
    setInput('');
    setStreaming(true);
    setPendingInterrupt(null);

    abortRef.current = api.sendChat(activeId, message, {
      onMessage: (msg) => actions.processMessages([msg]),
      onError: (err) => {
        console.error('chat error:', err);
        setStreaming(false);
      },
      onDone: () => {
        setStreaming(false);
        // refresh session list (title may have changed)
        api.listSessions().then(setSessions).catch(console.error);
        checkStatus(activeId);
      },
    });
  };

  const handleApproval = (body) => {
    if (!activeId || streaming) return;
    setStreaming(true);
    setPendingInterrupt(null);

    abortRef.current = api.sendApproval(activeId, body, {
      onMessage: (msg) => actions.processMessages([msg]),
      onError: (err) => {
        console.error('approval error:', err);
        setStreaming(false);
      },
      onDone: () => {
        setStreaming(false);
        api.listSessions().then(setSessions).catch(console.error);
        checkStatus(activeId);
      },
    });
  };

  return (
    <div className="app-layout">
      <SessionSidebar
        sessions={sessions}
        activeId={activeId}
        onSelect={setActiveId}
        onNew={handleNewSession}
        onDelete={handleDeleteSession}
      />
      <ChatPanel
        sessionId={activeId}
        streaming={streaming}
        input={input}
        onInputChange={setInput}
        onSend={handleSend}
        onAction={handleApproval}
        pendingInterrupt={pendingInterrupt}
      />
      <RightPanel sessionId={activeId} />
    </div>
  );
}

export default function App() {
  return (
    <A2UIProvider>
      <AppShell />
    </A2UIProvider>
  );
}
