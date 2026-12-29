import type { ResolvedTheme } from '../../context/ThemeContext';
import themeTokens from '../../theme.css' with { type: 'text' };

export function getPluginScreenTheme(theme: ResolvedTheme = 'dark'): string {
  return `${themeTokens}
html { color-scheme: ${theme}; }
html[data-theme="dark"] { color-scheme: dark; }
html[data-theme="light"] { color-scheme: light; }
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
:where(input[type="checkbox"], input[type="radio"]) {
  accent-color: var(--primary);
  width: 1rem;
  height: 1rem;
  margin: 0;
  flex-shrink: 0;
  cursor: pointer;
}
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
:root,
:root[data-theme="dark"] {
  --scrollbar-track: rgba(255, 255, 255, 0.06);
  --scrollbar-thumb: linear-gradient(180deg, rgba(100, 108, 255, 0.95), rgba(139, 92, 246, 0.9));
  --scrollbar-thumb-hover: linear-gradient(180deg, rgba(129, 140, 248, 0.98), rgba(168, 85, 247, 0.95));
  --alert-bg: rgba(244, 67, 54, 0.1);
  --alert-border: rgba(244, 67, 54, 0.4);
  --alert-text: #fecaca;
}
:root[data-theme="light"] {
  --scrollbar-track: rgba(15, 23, 42, 0.08);
  --scrollbar-thumb: linear-gradient(180deg, rgba(79, 70, 229, 0.75), rgba(99, 102, 241, 0.75));
  --scrollbar-thumb-hover: linear-gradient(180deg, rgba(67, 56, 202, 0.9), rgba(79, 70, 229, 0.9));
  --alert-bg: rgba(220, 38, 38, 0.08);
  --alert-border: rgba(220, 38, 38, 0.35);
  --alert-text: #991b1b;
}
:where(html, body, *) {
  scrollbar-width: thin;
  scrollbar-color: rgba(100, 108, 255, 0.75) var(--scrollbar-track);
}
:where(*)::-webkit-scrollbar { width: 10px; height: 10px; }
:where(*)::-webkit-scrollbar-track { background: var(--scrollbar-track); border-radius: 999px; }
:where(*)::-webkit-scrollbar-thumb {
  background: var(--scrollbar-thumb);
  border: 2px solid var(--scrollbar-track);
  border-radius: 999px;
}
:where(*)::-webkit-scrollbar-thumb:hover { background: var(--scrollbar-thumb-hover); }
:where(a) { color: var(--primary); text-decoration: underline; }
:where(a:hover) { color: var(--primary-hover); }
:where(label) { font-size: 0.9rem; color: var(--text-muted); }
:where(label.toggle) {
  color: var(--text-main);
  font-size: 0.875rem;
  gap: 0.625rem;
  min-height: 2.5rem;
  padding: 0.5rem 0.75rem;
  border: 1px solid var(--border-color);
  border-radius: 0.5rem;
  background: var(--bg-card);
  cursor: pointer;
  transition: border-color 0.15s ease;
}
:where(label.toggle:hover) { border-color: var(--text-muted); }
:where(details) { border-top: 1px solid var(--border-color); }
:where(summary) { color: var(--text-main); font-weight: 600; }
:where([role="status"]) { font-size: 0.875rem; color: var(--text-muted); }
:where([role="alert"]) {
  padding: 0.75rem 1rem;
  border: 1px solid var(--alert-border);
  border-radius: 0.5rem;
  background: var(--alert-bg);
  color: var(--alert-text);
}
`;
}

export const pluginScreenTheme = getPluginScreenTheme('dark');
