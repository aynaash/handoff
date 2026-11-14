package webui

const indexHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>Handoff — Agent Trace Dashboard (:4044)</title>
  <style>
    :root {
      --bg: #0b0f17;
      --panel: #111827;
      --panel-hover: #1e293b;
      --border: #1f2937;
      --text: #f3f4f6;
      --muted: #9ca3af;
      --accent: #38bdf8;
      --accent-soft: rgba(56, 189, 248, 0.12);
      --claude: #f59e0b;
      --claude-soft: rgba(245, 158, 11, 0.14);
      --green: #34d399;
      --green-soft: rgba(52, 211, 153, 0.12);
      --red: #f87171;
      --red-soft: rgba(248, 113, 113, 0.12);
      --mono: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      --sans: -apple-system, BlinkMacSystemFont, "Inter", "Segoe UI", Roboto, sans-serif;
    }
    * { box-sizing: border-box; margin: 0; padding: 0; }
    body {
      background: var(--bg);
      color: var(--text);
      font-family: var(--sans);
      height: 100vh;
      display: flex;
      overflow: hidden;
      font-size: 14px;
      line-height: 1.5;
    }
    /* Sidebar */
    .sidebar {
      width: 350px;
      min-width: 350px;
      background: var(--panel);
      border-right: 1px solid var(--border);
      display: flex;
      flex-direction: column;
      height: 100vh;
    }
    .brand {
      padding: 16px 18px;
      border-bottom: 1px solid var(--border);
      display: flex;
      align-items: center;
      justify-content: space-between;
    }
    .brand h1 {
      font-size: 15px;
      font-weight: 700;
      letter-spacing: -0.01em;
      display: flex;
      align-items: center;
      gap: 8px;
    }
    .brand-dot {
      width: 9px;
      height: 9px;
      border-radius: 50%;
      background: var(--accent);
      box-shadow: 0 0 10px var(--accent);
    }
    .port-badge {
      font-family: var(--mono);
      font-size: 11px;
      color: var(--muted);
      background: rgba(255,255,255,0.05);
      padding: 2px 7px;
      border-radius: 5px;
    }
    .filter-bar {
      padding: 10px 12px;
      border-bottom: 1px solid var(--border);
      display: flex;
      flex-direction: column;
      gap: 8px;
    }
    .scope-tabs {
      display: grid;
      grid-template-columns: 1fr 1fr 1fr;
      gap: 4px;
      background: var(--bg);
      padding: 3px;
      border-radius: 7px;
      border: 1px solid var(--border);
    }
    .scope-tab {
      background: transparent;
      color: var(--muted);
      border: none;
      padding: 5px 6px;
      font-size: 11.5px;
      font-weight: 600;
      border-radius: 5px;
      cursor: pointer;
      transition: all 0.15s;
    }
    .scope-tab.active {
      background: var(--panel-hover);
      color: var(--text);
    }
    .search-input {
      width: 100%;
      background: var(--bg);
      border: 1px solid var(--border);
      color: var(--text);
      padding: 7px 10px;
      border-radius: 6px;
      font-size: 12.5px;
      outline: none;
    }
    .search-input:focus { border-color: var(--accent); }
    .session-list {
      flex: 1;
      overflow-y: auto;
      padding: 8px;
      display: flex;
      flex-direction: column;
      gap: 6px;
    }
    .session-card {
      padding: 11px 12px;
      border-radius: 8px;
      border: 1px solid var(--border);
      background: rgba(255,255,255,0.015);
      cursor: pointer;
      transition: all 0.15s;
    }
    .session-card:hover {
      background: var(--panel-hover);
      border-color: #334155;
    }
    .session-card.active {
      background: var(--accent-soft);
      border-color: var(--accent);
    }
    .session-card-top {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 6px;
      margin-bottom: 4px;
    }
    .session-title {
      font-weight: 600;
      font-size: 13px;
      color: var(--text);
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .status-dot {
      width: 7px;
      height: 7px;
      border-radius: 50%;
      background: var(--muted);
      flex-shrink: 0;
    }
    .status-dot.running {
      background: var(--green);
      box-shadow: 0 0 8px var(--green);
    }
    .session-meta {
      font-size: 11.5px;
      color: var(--muted);
      display: flex;
      align-items: center;
      justify-content: space-between;
      margin-bottom: 6px;
      font-family: var(--mono);
    }
    .badges {
      display: flex;
      flex-wrap: wrap;
      gap: 4px;
    }
    .badge {
      font-size: 10.5px;
      padding: 1.5px 6px;
      border-radius: 4px;
      font-family: var(--mono);
      background: rgba(255,255,255,0.06);
      color: var(--muted);
    }
    .badge.claude { background: var(--claude-soft); color: var(--claude); }
    .badge.cwd { background: var(--green-soft); color: var(--green); }
    /* Main */
    .main {
      flex: 1;
      display: flex;
      flex-direction: column;
      height: 100vh;
      overflow: hidden;
    }
    .topbar {
      padding: 16px 24px;
      border-bottom: 1px solid var(--border);
      background: var(--panel);
      display: flex;
      align-items: flex-start;
      justify-content: space-between;
      gap: 16px;
    }
    .topbar-title h2 {
      font-size: 18px;
      font-weight: 700;
      margin-bottom: 4px;
    }
    .topbar-sub {
      font-family: var(--mono);
      font-size: 12px;
      color: var(--muted);
      display: flex;
      flex-wrap: wrap;
      gap: 12px;
    }
    .actions {
      display: flex;
      gap: 8px;
      flex-shrink: 0;
    }
    .btn {
      background: var(--panel-hover);
      color: var(--text);
      border: 1px solid #334155;
      padding: 7px 12px;
      border-radius: 6px;
      font-size: 12px;
      font-weight: 600;
      cursor: pointer;
      display: inline-flex;
      align-items: center;
      gap: 6px;
      transition: all 0.15s;
    }
    .btn:hover { border-color: var(--accent); color: var(--accent); }
    .btn.primary {
      background: var(--accent);
      color: #030712;
      border-color: var(--accent);
    }
    .btn.primary:hover { opacity: 0.9; color: #030712; }
    .nav-tabs {
      display: flex;
      gap: 4px;
      padding: 0 24px;
      background: var(--panel);
      border-bottom: 1px solid var(--border);
    }
    .nav-tab {
      background: transparent;
      color: var(--muted);
      border: none;
      border-bottom: 2px solid transparent;
      padding: 10px 14px;
      font-size: 13px;
      font-weight: 600;
      cursor: pointer;
      display: flex;
      align-items: center;
      gap: 6px;
    }
    .nav-tab.active {
      color: var(--accent);
      border-bottom-color: var(--accent);
    }
    .count-pill {
      font-family: var(--mono);
      font-size: 11px;
      padding: 1px 6px;
      border-radius: 10px;
      background: rgba(255,255,255,0.07);
    }
    .content {
      flex: 1;
      overflow-y: auto;
      padding: 22px 24px;
      max-width: 1100px;
    }
    .card {
      background: var(--panel);
      border: 1px solid var(--border);
      border-radius: 10px;
      padding: 16px 18px;
      margin-bottom: 16px;
    }
    .card.alert-red {
      border-color: rgba(248, 113, 113, 0.4);
      background: var(--red-soft);
    }
    .card.alert-blue {
      border-color: rgba(56, 189, 248, 0.35);
      background: var(--accent-soft);
    }
    .card-header {
      font-size: 12px;
      text-transform: uppercase;
      letter-spacing: 0.05em;
      color: var(--muted);
      font-weight: 700;
      margin-bottom: 8px;
      display: flex;
      align-items: center;
      justify-content: space-between;
    }
    .prompt-box {
      font-size: 14.5px;
      font-weight: 500;
      color: var(--text);
      white-space: pre-wrap;
    }
    pre, .code-block {
      background: #070a10;
      border: 1px solid var(--border);
      border-radius: 7px;
      padding: 12px;
      font-family: var(--mono);
      font-size: 12px;
      overflow-x: auto;
      white-space: pre-wrap;
      word-break: break-word;
      color: #e5e7eb;
      margin-top: 8px;
    }
    .thought-step {
      border-left: 2px solid #334155;
      padding-left: 16px;
      margin-left: 6px;
      margin-bottom: 18px;
      position: relative;
    }
    .thought-step::before {
      content: "";
      position: absolute;
      left: -5px;
      top: 4px;
      width: 8px;
      height: 8px;
      border-radius: 50%;
      background: var(--accent);
    }
    .thought-header {
      display: flex;
      align-items: center;
      gap: 8px;
      margin-bottom: 6px;
      font-family: var(--mono);
      font-size: 12px;
      color: var(--muted);
    }
    .thought-body {
      background: var(--panel);
      border: 1px solid var(--border);
      padding: 12px 14px;
      border-radius: 8px;
      color: #d1d5db;
      font-size: 13.5px;
      white-space: pre-wrap;
    }
    .action-pills {
      display: flex;
      flex-wrap: wrap;
      gap: 6px;
      margin-top: 8px;
    }
    .action-pill {
      font-family: var(--mono);
      font-size: 11px;
      padding: 3px 8px;
      border-radius: 5px;
      background: rgba(52, 211, 153, 0.1);
      color: var(--green);
      border: 1px solid rgba(52, 211, 153, 0.25);
    }
    .file-row {
      border: 1px solid var(--border);
      background: var(--panel);
      border-radius: 8px;
      margin-bottom: 8px;
      overflow: hidden;
    }
    .file-summary {
      padding: 10px 14px;
      display: flex;
      align-items: center;
      justify-content: space-between;
      cursor: pointer;
      font-family: var(--mono);
      font-size: 12.5px;
    }
    .file-summary:hover { background: var(--panel-hover); }
    .status-pill {
      font-size: 11px;
      padding: 2px 7px;
      border-radius: 4px;
      font-weight: 600;
    }
    .status-pill.ok { background: var(--green-soft); color: var(--green); }
    .status-pill.fail { background: var(--red-soft); color: var(--red); }
    .status-pill.mod { background: var(--claude-soft); color: var(--claude); }
    .toast {
      position: fixed;
      bottom: 20px;
      right: 20px;
      background: var(--green);
      color: #030712;
      padding: 10px 16px;
      border-radius: 8px;
      font-weight: 700;
      font-size: 13px;
      display: none;
      box-shadow: 0 10px 25px rgba(0,0,0,0.4);
    }
  </style>
</head>
<body>
  <aside class="sidebar">
    <div class="brand">
      <h1><span class="brand-dot"></span> Handoff UI</h1>
      <span class="port-badge">:4044</span>
    </div>
    <div class="filter-bar">
      <div class="scope-tabs">
        <button class="scope-tab active" onclick="setScope('all')" id="scope-all">All Sessions</button>
        <button class="scope-tab" onclick="setScope('cwd')" id="scope-cwd">This CWD</button>
        <button class="scope-tab" onclick="setScope('claude')" id="scope-claude">Claude</button>
      </div>
      <input type="text" class="search-input" id="search" placeholder="Filter by title, repo, or model..." oninput="renderSessionList()" />
    </div>
    <div class="session-list" id="session-list"></div>
  </aside>

  <main class="main">
    <div class="topbar">
      <div class="topbar-title">
        <h2 id="main-title">Loading session...</h2>
        <div class="topbar-sub" id="main-sub"></div>
      </div>
      <div class="actions">
        <button class="btn" onclick="copyEditorCmd()">Open in Editor (nvim)</button>
        <button class="btn" onclick="copyResumeCmd()">Copy Claude Resume CLI</button>
        <button class="btn primary" onclick="saveCheckpoint()">Save .handoff/ Checkpoint</button>
      </div>
    </div>

    <div class="nav-tabs">
      <button class="nav-tab active" onclick="setTab('brief')" id="tab-brief">Takeover Brief</button>
      <button class="nav-tab" onclick="setTab('thoughts')" id="tab-thoughts">
        Thought Process <span class="count-pill" id="count-thoughts">0</span>
      </button>
      <button class="nav-tab" onclick="setTab('files')" id="tab-files">
        Files & Diffs <span class="count-pill" id="count-files">0</span>
      </button>
      <button class="nav-tab" onclick="setTab('commands')" id="tab-commands">
        Commands & Errors <span class="count-pill" id="count-commands">0</span>
      </button>
    </div>

    <div class="content" id="content"></div>
  </main>

  <div class="toast" id="toast"></div>

  <script>
    let allSessions = [];
    let currentScope = 'all';
    let selectedSessionId = '';
    let currentDetail = null;
    let currentTab = 'brief';

    async function init() {
      const res = await fetch('/api/sessions');
      const data = await res.json();
      allSessions = data.sessions || [];
      // Default to 'cwd' if there are multiple sessions in current workspace, else 'all'
      const cwdCount = allSessions.filter(s => s.is_current_workspace).length;
      document.getElementById('scope-cwd').textContent = 'This CWD (' + cwdCount + ')';
      document.getElementById('scope-all').textContent = 'All (' + allSessions.length + ')';

      const params = new URLSearchParams(window.location.search);
      const qSession = params.get('session');
      if (qSession) {
        selectedSessionId = qSession;
      } else if (allSessions.length > 0) {
        selectedSessionId = allSessions[0].id;
      }
      renderSessionList();
      if (selectedSessionId) {
        await loadSession(selectedSessionId);
      }
    }

    function setScope(scope) {
      currentScope = scope;
      ['all', 'cwd', 'claude'].forEach(s => {
        document.getElementById('scope-' + s).classList.toggle('active', s === scope);
      });
      renderSessionList();
    }

    function filteredSessions() {
      const q = (document.getElementById('search').value || '').toLowerCase();
      return allSessions.filter(s => {
        if (currentScope === 'cwd' && !s.is_current_workspace) return false;
        if (currentScope === 'claude') {
          const models = (s.models_used || []).join(' ').toLowerCase();
          if (!models.includes('claude') && s.provider !== 'claude') return false;
        }
        if (!q) return true;
        const hay = [s.title, s.workspace_path, s.id, ...(s.models_used || [])].join(' ').toLowerCase();
        return hay.includes(q);
      });
    }

    function renderSessionList() {
      const list = document.getElementById('session-list');
      const items = filteredSessions();
      if (items.length === 0) {
        list.innerHTML = '<div style="padding:16px;color:var(--muted);font-size:12.5px;">No matching sessions found.</div>';
        return;
      }
      list.innerHTML = items.map(s => {
        const isRunning = (s.status || '').includes('RUNNING');
        const wsShort = (s.workspace_path || '').split('/').filter(Boolean).slice(-1)[0] || s.workspace_path;
        const models = (s.models_used || []).map(m => {
          const isClaude = m.toLowerCase().includes('claude');
          return '<span class="badge ' + (isClaude ? 'claude' : '') + '">' + escapeHtml(m) + '</span>';
        }).join('');
        return '<div class="session-card ' + (s.id === selectedSessionId ? 'active' : '') + '" onclick="loadSession(\'' + s.id + '\')">' +
          '<div class="session-card-top">' +
            '<div class="session-title">' + escapeHtml(s.title || s.id.slice(0,8)) + '</div>' +
            '<span class="status-dot ' + (isRunning ? 'running' : '') + '" title="' + escapeHtml(s.status) + '"></span>' +
          '</div>' +
          '<div class="session-meta">' +
            '<span>' + escapeHtml(wsShort) + ' · ' + s.step_count + ' steps</span>' +
            '<span>' + escapeHtml(s.id.slice(0,8)) + '</span>' +
          '</div>' +
          '<div class="badges">' +
            (s.is_current_workspace ? '<span class="badge cwd">CWD</span>' : '') +
            models +
          '</div>' +
        '</div>';
      }).join('');
    }

    async function loadSession(id) {
      selectedSessionId = id;
      renderSessionList();
      const res = await fetch('/api/session?id=' + encodeURIComponent(id));
      currentDetail = await res.json();
      renderMain();
    }

    function setTab(tab) {
      currentTab = tab;
      ['brief', 'thoughts', 'files', 'commands'].forEach(t => {
        document.getElementById('tab-' + t).classList.toggle('active', t === tab);
      });
      renderContent();
    }

    function renderMain() {
      if (!currentDetail || !currentDetail.checkpoint) return;
      const cp = currentDetail.checkpoint;
      document.getElementById('main-title').textContent = cp.session.title || cp.session.id;

      const branchInfo = cp.repo_state && cp.repo_state.is_git_repo
        ? 'git: ' + cp.repo_state.branch + ' (' + cp.repo_state.head_sha + ')'
        : 'non-git workspace';
      document.getElementById('main-sub').innerHTML =
        '<span>📁 ' + escapeHtml(cp.session.workspace_path) + '</span>' +
        '<span>🌿 ' + escapeHtml(branchInfo) + '</span>' +
        '<span>⚡ ' + cp.session.step_count + ' steps</span>';

      document.getElementById('count-thoughts').textContent = (cp.thought_process || []).length;
      document.getElementById('count-files').textContent = (cp.agent_modified_files || []).length;
      const failCount = (cp.failures || []).length;
      document.getElementById('count-commands').textContent = (cp.commands || []).length + (failCount ? ' (' + failCount + ' failed)' : '');

      renderContent();
    }

    function renderContent() {
      const container = document.getElementById('content');
      if (!currentDetail || !currentDetail.checkpoint) return;
      const cp = currentDetail.checkpoint;

      if (currentTab === 'brief') {
        const prompts = cp.recent_prompts || [];
        const lastPrompt = prompts.length > 0 ? prompts[prompts.length - 1] : 'No user prompt recorded.';
        const failures = cp.failures || [];
        const lastFail = failures.length > 0 ? failures[failures.length - 1] : null;

        let html = '';
        html += '<div class="card alert-blue">' +
          '<div class="card-header"><span>What You Last Asked For (Latest Prompt)</span><span>Prompt #' + prompts.length + '</span></div>' +
          '<div class="prompt-box">' + escapeHtml(lastPrompt) + '</div>' +
        '</div>';

        if (lastFail) {
          html += '<div class="card alert-red">' +
            '<div class="card-header"><span style="color:var(--red);">Attention: Unresolved Command Failure</span><span>Step ' + lastFail.step_index + ' · Exit ' + lastFail.exit_code + '</span></div>' +
            '<div style="font-family:var(--mono);font-size:12.5px;margin-bottom:6px;">$ ' + escapeHtml(lastFail.command) + '</div>' +
            (lastFail.output_snippet ? '<pre>' + escapeHtml(lastFail.output_snippet) + '</pre>' : '') +
          '</div>';
        }

        if (cp.last_agent_response) {
          html += '<div class="card">' +
            '<div class="card-header"><span>Where The Agent Stopped (Final Output)</span></div>' +
            '<div style="white-space:pre-wrap;font-size:13.5px;color:#e5e7eb;">' + escapeHtml(cp.last_agent_response) + '</div>' +
          '</div>';
        }

        if (prompts.length > 1) {
          html += '<div class="card">' +
            '<div class="card-header"><span>All Prompts in This Session (' + prompts.length + ')</span></div>' +
            prompts.map((p, idx) =>
              '<div style="padding:8px 0;border-bottom:1px solid var(--border);font-size:13px;">' +
                '<strong style="color:var(--accent);margin-right:8px;">#' + (idx + 1) + '</strong>' +
                escapeHtml(p.length > 260 ? p.slice(0, 260) + '...' : p) +
              '</div>'
            ).join('') +
          '</div>';
        }

        container.innerHTML = html;
        return;
      }

      if (currentTab === 'thoughts') {
        const thoughts = cp.thought_process || [];
        if (thoughts.length === 0) {
          container.innerHTML = '<div class="card">No internal thinking blocks recorded in this session.</div>';
          return;
        }
        container.innerHTML = thoughts.map(ts => {
          const isClaude = (ts.model || '').toLowerCase().includes('claude');
          const actions = (ts.actions || []).map(a => '<span class="action-pill">' + escapeHtml(a) + '</span>').join('');
          return '<div class="thought-step">' +
            '<div class="thought-header">' +
              '<strong>Step ' + ts.step_index + '</strong>' +
              (ts.model ? '<span class="badge ' + (isClaude ? 'claude' : '') + '">' + escapeHtml(ts.model) + '</span>' : '') +
            '</div>' +
            '<div class="thought-body">' + escapeHtml(ts.thinking) + '</div>' +
            (actions ? '<div class="action-pills">' + actions + '</div>' : '') +
          '</div>';
        }).join('');
        return;
      }

      if (currentTab === 'files') {
        const changed = (cp.repo_state && cp.repo_state.changed_files) || [];
        const touched = cp.agent_modified_files || [];
        let html = '<div class="card">' +
          '<div class="card-header"><span>Quick Editor Command</span></div>' +
          '<pre>' + escapeHtml(currentDetail.editor_cmd) + '</pre>' +
        '</div>';

        if (changed.length > 0) {
          html += '<h3 style="font-size:13px;color:var(--muted);text-transform:uppercase;margin:14px 0 8px;">Repository Changes & Diffs (' + changed.length + ')</h3>';
          html += changed.map((fc, idx) => {
            const hasDiff = !!fc.diff;
            return '<div class="file-row">' +
              '<div class="file-summary" onclick="toggleDiff(' + idx + ')">' +
                '<span>' + escapeHtml(fc.path) + (fc.touched_by_agent ? ' <span class="badge cwd">agent edited</span>' : '') + '</span>' +
                '<span class="status-pill mod">' + escapeHtml(fc.status) + (hasDiff ? ' · click for diff' : '') + '</span>' +
              '</div>' +
              (hasDiff ? '<div id="diff-' + idx + '" style="display:none;padding:0 12px 12px;"><pre>' + escapeHtml(fc.diff) + '</pre></div>' : '') +
            '</div>';
          }).join('');
        } else if (touched.length > 0) {
          html += '<div class="card"><div class="card-header"><span>Files Touched by Agent</span></div>' +
            touched.map(f => '<div style="font-family:var(--mono);font-size:12.5px;padding:4px 0;">• ' + escapeHtml(f) + '</div>').join('') +
          '</div>';
        } else {
          html += '<div class="card">No modified files recorded in this session.</div>';
        }
        container.innerHTML = html;
        return;
      }

      if (currentTab === 'commands') {
        const cmds = cp.commands || [];
        if (cmds.length === 0) {
          container.innerHTML = '<div class="card">No terminal commands executed in this session.</div>';
          return;
        }
        container.innerHTML = cmds.map((c, idx) => {
          const pillClass = c.failed ? 'fail' : 'ok';
          const pillText = c.failed ? 'EXIT ' + c.exit_code + ' (FAIL)' : 'EXIT 0 (OK)';
          return '<div class="file-row">' +
            '<div class="file-summary" onclick="toggleCmd(' + idx + ')">' +
              '<span><strong>Step ' + c.step_index + ':</strong> ' + escapeHtml(c.summary || c.command) + '</span>' +
              '<span class="status-pill ' + pillClass + '">' + pillText + '</span>' +
            '</div>' +
            '<div id="cmd-' + idx + '" style="display:' + (c.failed ? 'block' : 'none') + ';padding:0 12px 12px;">' +
              '<pre>$ ' + escapeHtml(c.command) + '\n\n' + escapeHtml(c.output_snippet || '(no output)') + '</pre>' +
            '</div>' +
          '</div>';
        }).join('');
      }
    }

    function toggleDiff(idx) {
      const el = document.getElementById('diff-' + idx);
      if (el) el.style.display = el.style.display === 'none' ? 'block' : 'none';
    }

    function toggleCmd(idx) {
      const el = document.getElementById('cmd-' + idx);
      if (el) el.style.display = el.style.display === 'none' ? 'block' : 'none';
    }

    function copyEditorCmd() {
      if (!currentDetail) return;
      navigator.clipboard.writeText(currentDetail.editor_cmd);
      showToast('Copied editor command to clipboard!');
    }

    function copyResumeCmd() {
      if (!currentDetail || !currentDetail.checkpoint) return;
      const cp = currentDetail.checkpoint;
      const cmd = 'handoff checkpoint -d "' + cp.session.workspace_path + '" -s ' + cp.session.id +
        ' && handoff resume -d "' + cp.session.workspace_path + '" --agent claude';
      navigator.clipboard.writeText(cmd);
      showToast('Copied Claude Code resume command!');
    }

    async function saveCheckpoint() {
      if (!selectedSessionId) return;
      const res = await fetch('/api/checkpoint?id=' + encodeURIComponent(selectedSessionId), { method: 'POST' });
      const data = await res.json();
      showToast('Saved checkpoint to ' + data.latest_md_path);
    }

    function showToast(msg) {
      const t = document.getElementById('toast');
      t.textContent = msg;
      t.style.display = 'block';
      setTimeout(() => { t.style.display = 'none'; }, 2800);
    }

    function escapeHtml(s) {
      return String(s || '')
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;');
    }

    init();
  </script>
</body>
</html>
`
