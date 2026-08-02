import React, { useState, useRef, KeyboardEvent, useCallback, useEffect } from 'react';
import { PrismLight as SyntaxHighlighter } from 'react-syntax-highlighter';
import { dracula } from 'react-syntax-highlighter/dist/cjs/styles/prism';
import cyphernetes, { CYPHER_LANGUAGE } from '../utils/cypherHighlight';
import HistoryModal from './HistoryModal';
import './QueryInput.css';

// Register a Cypher grammar that highlights both single-line (//) and
// multi-line (/* */) comments.
SyntaxHighlighter.registerLanguage(CYPHER_LANGUAGE, cyphernetes);

interface QueryInputProps {
  onSubmit: (query: string, selectedText: string | null) => void;
  isLoading: boolean;
  queryStatus: {
    numQueries: number;
    status: 'succeeded' | 'failed';
    time: number;
  } | null;
  isHistoryModalOpen: boolean;
  setIsHistoryModalOpen: (isOpen: boolean) => void;
  isPanelOpen: boolean;
}

const QueryInput: React.FC<QueryInputProps> = ({
  onSubmit,
  isLoading,
  queryStatus,
  isHistoryModalOpen,
  setIsHistoryModalOpen,
  isPanelOpen
}) => {
  const [query, setQuery] = useState('');
  const [isFocused, setIsFocused] = useState(false);
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  const [queryHistory, setQueryHistory] = useState<string[]>([]);

  const [isDryRunMode, setIsDryRunMode] = useState(false);

  useEffect(() => {
    const savedHistory = localStorage.getItem('queryHistory');
    if (savedHistory) {
      setQueryHistory(JSON.parse(savedHistory));
    }
  }, []);

  const saveQueryToHistory = (newQuery: string) => {
    const updatedHistory = [newQuery, ...queryHistory.filter(q => q !== newQuery)].slice(0, 1000);
    setQueryHistory(updatedHistory);
    localStorage.setItem('queryHistory', JSON.stringify(updatedHistory));
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const selectedText = window.getSelection()?.toString() || null;
    saveQueryToHistory(query);
    onSubmit(query, selectedText);
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && e.shiftKey) {
      e.preventDefault();
      handleSubmit(e);
    }
  };

  const handleQueryChange = (e: React.ChangeEvent<HTMLTextAreaElement>) => {
    setQuery(e.target.value);
  };

  const fetchDryRunState = useCallback(async () => {
    try {
      // Use the new config endpoint
      const response = await fetch('/api/config');
      if (!response.ok) {
        throw new Error('Failed to fetch configuration');
      }
      const data = await response.json();
      setIsDryRunMode(data.dryRun);
    } catch (error) {
      console.error('Failed to fetch configuration:', error);
    }
  }, []);

  useEffect(() => {
    fetchDryRunState();
  }, [fetchDryRunState]);

  const toggleDryRunMode = (e: React.MouseEvent) => {
    // Prevent the button from submitting the form
    e.preventDefault();
    e.stopPropagation();

    // Use the new config endpoint with the updated value
    fetch('/api/config', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({
        dryRun: !isDryRunMode,
      }),
    })
      .then(response => response.json())
      .then(data => {
        setIsDryRunMode(data.dryRun);
      })
      .catch(error => {
        console.error('Error updating configuration:', error);
      });
  };

  return (
    <form className={`query-input-form ${isFocused ? 'focused' : ''} ${!isPanelOpen ? 'panel-closed' : ''}`} onSubmit={handleSubmit}>
      <div className="query-editor">
        <div className="context-indicator">
          <button
            type="button"
            className={`dry-run-toggle ${isDryRunMode ? 'active' : ''}`}
            onClick={toggleDryRunMode}
            title="Toggle dry-run mode"
          >
            {isDryRunMode ? 'Dry Run: ON' : 'Dry Run: OFF'}
          </button>
        </div>
        <SyntaxHighlighter
          language={CYPHER_LANGUAGE}
          style={dracula}
          wrapLines={true}
          wrapLongLines={true}
          customStyle={{
            margin: 0,
            padding: '1rem',
            fontSize: '14px',
            lineHeight: '1.5',
            backgroundColor: 'transparent',
            fontFamily: "'Consolas', 'Monaco', 'Andale Mono', 'Ubuntu Mono', monospace",
          }}
        >
          {query}
        </SyntaxHighlighter>
        <textarea
          ref={textareaRef}
          value={query}
          onChange={handleQueryChange}
          onKeyDown={handleKeyDown}
          onFocus={() => setIsFocused(true)}
          onBlur={() => setIsFocused(false)}
          placeholder="Your Cyphernetes query here..."
          rows={5}
          disabled={isLoading}
          className="query-textarea"
          spellCheck="false"
        />
        <button type="submit" className="submit-button" disabled={isLoading}>
          {isLoading ? 'Executing...' : 'Execute Query'}
        </button>
        <button
          type="button"
          className="history-button"
          onClick={() => setIsHistoryModalOpen(true)}
        >
          History ({navigator.platform.includes('Mac') ? '⌘' : 'Ctrl'}+K)
        </button>
        {queryStatus && (
          <div className="query-status">
            <span className="query-status-count">{queryStatus.numQueries}</span> {queryStatus.numQueries === 1 ? 'query' : 'queries'}
            <span className={`query-status-result ${queryStatus.status}`}>{queryStatus.status}</span> in
            <span className="query-status-time">{queryStatus.time.toFixed(2)}s</span>
          </div>
        )}
      </div>
      <HistoryModal
        isOpen={isHistoryModalOpen}
        onClose={() => setIsHistoryModalOpen(false)}
        history={queryHistory}
        onSelectQuery={(selectedQuery) => {
          setQuery(selectedQuery);
        }}
      />
    </form>
  );
};

export default QueryInput;
