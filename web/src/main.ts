import { mount } from 'svelte';
import App from './App.svelte';
import { applyTheme, storedTheme } from './lib/theme';
import './app.css';

// index.html's head script set data-theme; this also sets theme-color.
applyTheme(storedTheme());
mount(App, { target: document.getElementById('app')! });
