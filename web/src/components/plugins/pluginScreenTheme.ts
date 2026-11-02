import themeTokens from '../../theme.css?raw';

export const pluginScreenTheme = `${themeTokens}
html { color-scheme: dark; }
:where(body) {
  box-sizing: border-box;
  margin: 0;
  min-height: 100vh;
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
`;
