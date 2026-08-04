import React, { useState, useCallback, useRef, useEffect } from 'react';
import QueryInput from './components/QueryInput';
import ResultsDisplay from './components/ResultsDisplay';
import GraphVisualization from './components/GraphVisualization';
import { executeQuery, fetchResourceProperties, QueryResponse } from './api/queryApi';
import { splitQueries } from './utils/queries';
import './App.css';

interface AccumulatedResult {
  [key: string]: any;
}

interface QueryStatus {
  numQueries: number;
  status: 'succeeded' | 'failed';
  time: number;
}

interface AggregateResult {
  [key: string]: any;
}

// Drag-to-resize for one axis. Returns the dragged size in pixels (null until the user has
// actually dragged at least once, so callers can fall back to their CSS default until then)
// and the mousedown handler to put on the resizer bar. containerRef, when given, makes drag
// position relative to that element's own top/left instead of the viewport's -- needed for the
// query-input/graph-panel split, which doesn't start at the window's edge.
function useDragResize(axis: 'x' | 'y', containerRef?: React.RefObject<HTMLElement | null>) {
  const [size, setSize] = useState<number | null>(null);
  const dragging = useRef(false);

  const onMouseDown = useCallback((e: React.MouseEvent) => {
    dragging.current = true;
    e.preventDefault();
  }, []);

  useEffect(() => {
    const onMouseMove = (e: MouseEvent) => {
      if (!dragging.current) return;
      const origin = containerRef?.current
        ? (axis === 'x' ? containerRef.current.getBoundingClientRect().left : containerRef.current.getBoundingClientRect().top)
        : 0;
      const pos = (axis === 'x' ? e.clientX : e.clientY) - origin;
      setSize(pos);
      // GraphVisualization sizes its canvas from its container's clientWidth/clientHeight on
      // window 'resize' -- dragging a panel boundary doesn't fire that natively, so nudge it
      // ourselves each frame the drag moves so the graph visibly keeps pace with the drag.
      window.dispatchEvent(new Event('resize'));
    };
    const onMouseUp = () => {
      dragging.current = false;
    };
    window.addEventListener('mousemove', onMouseMove);
    window.addEventListener('mouseup', onMouseUp);
    return () => {
      window.removeEventListener('mousemove', onMouseMove);
      window.removeEventListener('mouseup', onMouseUp);
    };
  }, [axis, containerRef]);

  return [size, onMouseDown] as const;
}

function App() {
  const [originalQueryResult, setOriginalQueryResult] = useState<QueryResponse | null>(null);
  const [filteredResult, setFilteredResult] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [isPanelOpen, setIsPanelOpen] = useState(true);
  const [queryStatus, setQueryStatus] = useState<QueryStatus | null>(null);
  const graphRef = useRef<{ resetGraph: () => void } | null>(null);
  const [isHistoryModalOpen, setIsHistoryModalOpen] = useState(false);
  const [aggregateResults, setAggregateResults] = useState<AggregateResult>({});
  const [darkTheme, setDarkTheme] = useState(false);
  const [format, setFormat] = useState<'yaml' | 'json'>('yaml');
  const [queryTimestamp, setQueryTimestamp] = useState<number>(0);
  const [selectedResource, setSelectedResource] = useState<{
    kind: string;
    id: string;
    name: string;
    properties: string | null;
    loading: boolean;
    error: string | null;
  } | null>(null);

  const rightPanelRef = useRef<HTMLDivElement>(null);
  const [leftPanelWidth, onLeftResizerMouseDown] = useDragResize('x');
  const [queryInputHeight, onRowResizerMouseDown] = useDragResize('y', rightPanelRef);

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
        e.preventDefault();
        setIsHistoryModalOpen(prev => !prev);
      }
    };

    window.addEventListener('keydown', handleKeyDown);

    return () => {
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, []);

  const handleQuerySubmit = async (query: string, selectedText: string | null) => {
    setIsLoading(true);
    setError(null);
    setQueryTimestamp(Date.now());
    const startTime = performance.now();
    try {
      if (graphRef.current && typeof graphRef.current.resetGraph === 'function') {
        graphRef.current.resetGraph();
      }
      setSelectedResource(null);

      const queries = splitQueries(selectedText || query);

      const results: QueryResponse[] = [];
      const combinedData: AccumulatedResult = {};
      let newAggregateResults: AggregateResult = {};

      for (let queryIndex = 0; queryIndex < queries.length; queryIndex++) {
        const result = await executeQuery(queries[queryIndex]);
        if (result && result.result) {
          results.push(result);

          const parsedResult = JSON.parse(result.result);
          for (const [key, value] of Object.entries(parsedResult)) {
            if (key === 'aggregate') {
              if (typeof value === 'object' && value !== null) {
                newAggregateResults = { ...newAggregateResults, ...value };
              } else {
                console.warn(`Unexpected aggregate value type: ${typeof value}`);
              }
            } else {
              // Each query's Data is keyed row_0, row_1, ... (pkg/executor's row-based shape,
              // not the old Kubernetes Kind-keyed-array shape). Prefix with the query's index
              // when merging multiple semicolon-separated statements so keys from different
              // queries never collide.
              const mergedKey = queries.length > 1 ? `q${queryIndex}_${key}` : key;
              combinedData[mergedKey] = value;
            }
          }
        }
      }

      setAggregateResults(newAggregateResults);

      // Merge results
      const mergedResult: QueryResponse = {
        result: JSON.stringify(
          {
            ...combinedData,
            ...(Object.keys(newAggregateResults).length > 0 ? { aggregate: newAggregateResults } : {})
          },
          null,
          2
        ),
        graph: results.reduce((acc, curr) => {
          if (curr.graph) {
            const accJson = acc ? JSON.parse(acc) : { Nodes: [], Edges: [] };
            const currGraphJson = JSON.parse(curr.graph);
            const currNodes = currGraphJson.Nodes ?? [];
            const currEdges = currGraphJson.Edges ?? [];
            const accNodes = accJson.Nodes;
            const accEdges = accJson.Edges;
            return JSON.stringify({
              Nodes: [...accNodes, ...currNodes],
              Edges: [...accEdges, ...currEdges]
            });
          }
          return acc;
        }, ''),
      };

      setOriginalQueryResult(mergedResult);
      const parsedResult = JSON.parse(mergedResult.result);
      setFilteredResult(JSON.stringify(parsedResult, null, 2));

      const endTime = performance.now();
      setQueryStatus({
        numQueries: queries.length,
        status: 'succeeded',
        time: (endTime - startTime) / 1000,
      });
    } catch (err) {
      console.error('App: Error occurred', err);
      setError('An error occurred while executing the query: ' + err);
      console.error(err);
      setOriginalQueryResult(null);
      setFilteredResult(null);
      if (graphRef.current && typeof graphRef.current.resetGraph === 'function') {
        graphRef.current.resetGraph();
      }
      setSelectedResource(null);

      const endTime = performance.now();
      setQueryStatus({
        numQueries: 1,
        status: 'failed',
        time: (endTime - startTime) / 1000,
      });
    } finally {
      setIsLoading(false);
    }
  };

  const handleNodeHover = useCallback((_highlightedNodes: Set<any>) => {
    // Left-panel filtering-by-hover used a resource-kind-keyed scheme the backend hasn't
    // produced since sub-project 5 (pkg/executor's row-based Data shape) -- retired here.
    // GraphVisualization's own in-canvas highlight rendering doesn't depend on this callback
    // doing anything; onNodeClick (handleNodeClick above) now drives the left panel instead.
  }, []);

  const handleNodeClick = useCallback((node: { kind: string; id: string; name: string } | null) => {
    if (!node) {
      setSelectedResource(null);
      return;
    }

    setSelectedResource({ kind: node.kind, id: node.id, name: node.name, properties: null, loading: true, error: null });

    fetchResourceProperties(node.kind, node.id)
      .then((properties) => {
        setSelectedResource((prev) =>
          prev && prev.id === node.id ? { ...prev, properties, loading: false } : prev
        );
      })
      .catch((err) => {
        setSelectedResource((prev) =>
          prev && prev.id === node.id ? { ...prev, error: String(err), loading: false } : prev
        );
      });
  }, []);

  const hasResults = originalQueryResult && originalQueryResult.result && Object.keys(JSON.parse(originalQueryResult.result)).length > 0;

  return (
    <div
      className={`App ${!isPanelOpen ? 'left-sidebar-closed' : ''} ${isHistoryModalOpen ? 'history-modal-open' : ''}`}
      style={isPanelOpen && leftPanelWidth != null ? { gridTemplateColumns: `minmax(200px, ${leftPanelWidth}px) 6px minmax(300px, 1fr)` } : undefined}
    >
      {!isPanelOpen && (
        <button className="toggle-button" onClick={() => {
          setIsPanelOpen(!isPanelOpen);
          setTimeout(() => {
            window.dispatchEvent(new Event('resize'));
          }, 10);
        }}>
          {"→"}
        </button>
      )}
      <div className={`left-panel ${!isPanelOpen ? 'closed' : ''} ${hasResults ? 'has-results' : ''}`}>
        {isPanelOpen && (
          <>
            <button className="toggle-button panel-close-button" onClick={() => {
              setIsPanelOpen(false);
              setTimeout(() => {
                window.dispatchEvent(new Event('resize'));
              }, 10);
            }}>
              {"←"}
            </button>
            {selectedResource ? (
              <>
                <button
                  className="back-to-results-button"
                  onClick={() => setSelectedResource(null)}
                >
                  {"← Back to query results"}
                </button>
                <ResultsDisplay
                  result={selectedResource.properties}
                  error={selectedResource.error}
                  message={selectedResource.loading ? `Loading ${selectedResource.name}...` : null}
                  darkTheme={darkTheme}
                  format="json"
                  key={`resource-${selectedResource.id}`}
                />
              </>
            ) : (
              <ResultsDisplay
                result={filteredResult}
                error={error}
                darkTheme={darkTheme}
                format={format}
                key={`results-${queryTimestamp}`}
              />
            )}
            {!selectedResource && hasResults && (
              <div>
              <div className="filter-options-container">
                <label className="custom-checkbox small">
                  <input
                    type="checkbox"
                    checked={darkTheme}
                    onChange={(e) => setDarkTheme(e.target.checked)}
                  />
                  <span className="checkmark"></span>
                  Flat Background
                </label>
              </div>
              <div className="format-selector">
                <label className="custom-radio">
                  <input
                    type="radio"
                    name="format"
                    value="yaml"
                    checked={format === 'yaml'}
                    onChange={(e) => setFormat('yaml')}
                  />
                  <span className="radio-mark"></span>
                  YAML
                </label>
                <label className="custom-radio">
                  <input
                    type="radio"
                    name="format"
                    value="json"
                    checked={format === 'json'}
                    onChange={(e) => setFormat('json')}
                  />
                  <span className="radio-mark"></span>
                  JSON
                </label>
              </div>
            </div>
            )}
          </>
        )}
      </div>
      {isPanelOpen && (
        <div
          className="panel-resizer panel-resizer-vertical"
          onMouseDown={onLeftResizerMouseDown}
        />
      )}
      <div
        className="right-panel"
        ref={rightPanelRef}
        style={isPanelOpen && queryInputHeight != null ? { gridTemplateRows: `minmax(120px, ${queryInputHeight}px) 6px minmax(200px, 1fr)` } : undefined}
      >
        <button className="toggle-button right-toggle" onClick={() => {
            setIsPanelOpen(!isPanelOpen);
            setTimeout(() => {
            window.dispatchEvent(new Event('resize'));
            }, 10);
        }}>
            {"→"}
        </button>
        <div className="query-input">
          <QueryInput
            onSubmit={handleQuerySubmit}
            isLoading={isLoading}
            queryStatus={queryStatus}
            isHistoryModalOpen={isHistoryModalOpen}
            setIsHistoryModalOpen={setIsHistoryModalOpen}
            isPanelOpen={isPanelOpen}
          />
        </div>
        {isPanelOpen && (
          <div
            className="panel-resizer panel-resizer-horizontal"
            onMouseDown={onRowResizerMouseDown}
          />
        )}
        <div className="graph-panel">
          <GraphVisualization
            ref={graphRef}
            data={originalQueryResult?.graph ?? null}
            onNodeHover={handleNodeHover}
            onNodeClick={handleNodeClick}
          />
        </div>
      </div>
    </div>
  );
}

export default App;