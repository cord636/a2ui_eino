const BASE = '';

export async function listSessions() {
  const res = await fetch(`${BASE}/sessions`);
  if (!res.ok) throw new Error(`list sessions: ${res.status}`);
  return res.json();
}

export async function createSession() {
  const res = await fetch(`${BASE}/sessions`, { method: 'POST' });
  if (!res.ok) throw new Error(`create session: ${res.status}`);
  return res.json(); // { id }
}

export async function deleteSession(id) {
  const res = await fetch(`${BASE}/sessions/${id}`, { method: 'DELETE' });
  if (!res.ok && res.status !== 204) throw new Error(`delete session: ${res.status}`);
}

export async function getSessionStatus(id) {
  const res = await fetch(`${BASE}/sessions/${id}/status`);
  if (!res.ok) throw new Error(`get status: ${res.status}`);
  return res.json();
}

/**
 * Fetch initial render state (NDJSON) and return parsed A2UI messages.
 */
export async function fetchRender(id) {
  const res = await fetch(`${BASE}/sessions/${id}/render`);
  if (!res.ok) throw new Error(`fetch render: ${res.status}`);
  const text = await res.text();
  return parseNDJSON(text);
}

/**
 * Send a chat message and stream SSE events.
 * Calls `onMessage` for each parsed A2UI message.
 * Returns a promise that resolves when the stream ends.
 */
export function sendChat(id, message, { onMessage, onError, onDone }) {
  const controller = new AbortController();

  fetch(`${BASE}/sessions/${id}/chat`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ message }),
    signal: controller.signal,
  })
    .then(async (res) => {
      if (!res.ok) {
        const err = await res.text();
        onError?.(new Error(err));
        return;
      }
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buf = '';

      while (true) {
        const { done, value } = await reader.read();
        if (done) break;

        buf += decoder.decode(value, { stream: true });
        const lines = buf.split('\n');
        buf = lines.pop(); // keep incomplete line

        for (const line of lines) {
          const trimmed = line.trim();
          if (!trimmed) continue;

          // SSE format: lines may be "data: {...}" or raw JSON
          const jsonStr = trimmed.startsWith('data:')
            ? trimmed.slice(5).trim()
            : trimmed;

          if (!jsonStr || jsonStr === '') continue;

          try {
            const msg = JSON.parse(jsonStr);
            onMessage?.(msg);
          } catch {
            // skip malformed lines
          }
        }
      }

      // process remaining buffer
      if (buf.trim()) {
        const jsonStr = buf.trim().startsWith('data:')
          ? buf.trim().slice(5).trim()
          : buf.trim();
        if (jsonStr) {
          try {
            const msg = JSON.parse(jsonStr);
            onMessage?.(msg);
          } catch { /* skip */ }
        }
      }

      onDone?.();
    })
    .catch((err) => {
      if (err.name !== 'AbortError') onError?.(err);
    });

  return controller;
}

/**
 * Send an approval and stream SSE events (same format as sendChat).
 */
export function sendApproval(id, body, { onMessage, onError, onDone }) {
  const controller = new AbortController();

  fetch(`${BASE}/sessions/${id}/approve`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: controller.signal,
  })
    .then(async (res) => {
      if (!res.ok) {
        const err = await res.text();
        onError?.(new Error(err));
        return;
      }
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buf = '';

      while (true) {
        const { done, value } = await reader.read();
        if (done) break;

        buf += decoder.decode(value, { stream: true });
        const lines = buf.split('\n');
        buf = lines.pop();

        for (const line of lines) {
          const trimmed = line.trim();
          if (!trimmed) continue;
          const jsonStr = trimmed.startsWith('data:')
            ? trimmed.slice(5).trim()
            : trimmed;
          if (!jsonStr) continue;
          try {
            const msg = JSON.parse(jsonStr);
            onMessage?.(msg);
          } catch { /* skip */ }
        }
      }

      if (buf.trim()) {
        const jsonStr = buf.trim().startsWith('data:')
          ? buf.trim().slice(5).trim()
          : buf.trim();
        if (jsonStr) {
          try {
            const msg = JSON.parse(jsonStr);
            onMessage?.(msg);
          } catch { /* skip */ }
        }
      }

      onDone?.();
    })
    .catch((err) => {
      if (err.name !== 'AbortError') onError?.(err);
    });

  return controller;
}

function parseNDJSON(text) {
  const messages = [];
  for (const line of text.split('\n')) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    try {
      messages.push(JSON.parse(trimmed));
    } catch { /* skip */ }
  }
  return messages;
}
