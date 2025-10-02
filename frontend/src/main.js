import React from 'react';
import { createRoot } from 'react-dom/client';
import App from './App';
import './App.css';

// Импортируем сгенерированные Wails привязки
import * as Backend from '../wailsjs/go/backend/Backend';
import * as Models from '../wailsjs/go/models';

// Привязываем Backend и Models к глобальному объекту window
// Это позволяет компонентам React обращаться к ним через window.backend.Backend и window.backend.Models
window.backend = {
    Backend: Backend,
    Models: Models,
};

const container = document.getElementById('app');
const root = createRoot(container);
root.render(<App />);