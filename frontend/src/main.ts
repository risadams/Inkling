// First, before anything can call Go: every call carries this launch's key (ADR 0006).
import { installBridge } from './lib/bridge'
import { mount } from 'svelte'
// The brand canvas's typefaces, inside the app: nothing is fetched (ADR 0008). Fraunces with
// all its axes (weight, optical size, softness and wonk), upright and italic.
import '@fontsource-variable/fraunces/full.css'
import '@fontsource-variable/fraunces/full-italic.css'
import '@fontsource-variable/jetbrains-mono'
import '@fontsource-variable/caveat'
import './style.css'
import App from './App.svelte'

installBridge()
mount(App, { target: document.getElementById('app')! })
