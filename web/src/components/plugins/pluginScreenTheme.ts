import themeTokens from '../../theme.css?raw';

export const pluginScreenTheme = `${themeTokens}
html { color-scheme: dark; }
:where(body) {
  box-sizing: border-box;
  margin: 0;
  padding: 1rem;
  background: var(--bg-dark);
  color: var(--text-main);
  font: 400 1rem/1.5 Inter, system-ui, Avenir, Helvetica, Arial, sans-serif;
}
:where(form) { display: grid; gap: 0.75rem; }
:where(button, input, select, textarea) { box-sizing: border-box; color: inherit; font: inherit; }
:where(input:not([type="checkbox"]):not([type="radio"]), select, textarea) {
  width: 100%;
  min-height: 2.5rem;
  padding: 0.5rem 0.75rem;
  border: 1px solid var(--border-color);
  border-radius: 0.375rem;
  background: var(--bg-card);
}
:where(input:not([type="checkbox"]):not([type="radio"]), select, textarea):hover:not(:disabled) {
  border-color: var(--text-muted);
}
:where(textarea) { min-height: 5rem; resize: vertical; }
:where(input[type="checkbox"], input[type="radio"]) { accent-color: var(--primary); }
:where(input, textarea)::placeholder { color: var(--text-muted); }
:where(button) {
  min-height: 2.5rem;
  padding: 0.5rem 0.75rem;
  border: 1px solid var(--border-color);
  border-radius: 0.375rem;
  background: var(--bg-card);
  cursor: pointer;
}
:where(button:hover:not(:disabled)) {
  border-color: var(--primary-hover);
  background: var(--bg-sidebar);
}
:where(button:active:not(:disabled)) { background: var(--bg-dark); }
:where(button:disabled, input:disabled, select:disabled, textarea:disabled) {
  cursor: not-allowed;
  opacity: 0.6;
}
:where(button, input, select, textarea):focus-visible {
  outline: 3px solid var(--primary);
  outline-offset: 2px;
}
:root {
  --scrollbar-track: rgba(255, 255, 255, 0.06);
  --scrollbar-thumb: linear-gradient(180deg, rgba(100, 108, 255, 0.95), rgba(139, 92, 246, 0.9));
  --scrollbar-thumb-hover: linear-gradient(180deg, rgba(129, 140, 248, 0.98), rgba(168, 85, 247, 0.95));
}
:where(html, body, *) {
  scrollbar-width: thin;
  scrollbar-color: rgba(100, 108, 255, 0.75) var(--scrollbar-track);
}
:where(*)::-webkit-scrollbar { width: 10px; height: 10px; }
:where(*)::-webkit-scrollbar-track { background: var(--scrollbar-track); border-radius: 999px; }
:where(*)::-webkit-scrollbar-thumb {
  background: var(--scrollbar-thumb);
  border: 2px solid rgba(255, 255, 255, 0.06);
  border-radius: 999px;
}
:where(*)::-webkit-scrollbar-thumb:hover { background: var(--scrollbar-thumb-hover); }
:where(a) { color: var(--primary); text-decoration: underline; }
:where(a:hover) { color: var(--primary-hover); }
:where(label) { font-size: 0.9rem; color: var(--text-muted); }
:where(label.toggle) { color: var(--text-main); gap: 0.5rem; }
:where(details) { border-top: 1px solid var(--border-color); }
:where(summary) { color: var(--text-main); font-weight: 600; }
:where([role="status"]) { font-size: 0.875rem; color: var(--text-muted); }
:where([role="alert"]) {
  padding: 0.75rem 1rem;
  border: 1px solid rgba(244, 67, 54, 0.4);
  border-radius: 0.5rem;
  background: rgba(244, 67, 54, 0.1);
  color: #fecaca;
}
`;
