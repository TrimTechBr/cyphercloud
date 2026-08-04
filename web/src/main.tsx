import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'

console.log(`CypherCloud Web Interface

Wanna help build this thing?
Visit https://github.com/TrimTechBr/cyphercloud`)
ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
)