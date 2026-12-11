// First, before anything can call Go: every call carries this launch's key (ADR 0006).
import { installBridge } from './lib/bridge'
import { mount } from 'svelte'
import './style.css'
import App from './App.svelte'

installBridge()
mount(App, { target: document.getElementById('app')! })
