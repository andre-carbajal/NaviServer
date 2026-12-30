import { type Root, createRoot } from 'react-dom/client';

import { StrictMode } from 'react';

import './App.css';
import App from './App.tsx';

const rootElement = document.getElementById('root')!;
const app = (
  <StrictMode>
    <App />
  </StrictMode>
);

if (import.meta.hot) {
  const hotData = import.meta.hot.data as { root?: Root };
  const root = (hotData.root ??= createRoot(rootElement));
  root.render(app);
} else {
  createRoot(rootElement).render(app);
}
