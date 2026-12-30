import '@fontsource-variable/inter';
import '@fontsource-variable/geist-mono';
import './styles/tokens.css';
import './styles/layout.css';
import './styles/scenes.css';
import { StrictMode } from 'react';
import { createRoot, hydrateRoot } from 'react-dom/client';
import content from 'virtual:website-content';
import { App } from './app.tsx';

const container = document.getElementById('root');

if (!container) {
    throw new Error('Root element #root not found.');
}

const app = (
    <StrictMode>
        <App content={content} />
    </StrictMode>
);

if (container.hasChildNodes()) {
    hydrateRoot(container, app);
} else {
    createRoot(container).render(app);
}
