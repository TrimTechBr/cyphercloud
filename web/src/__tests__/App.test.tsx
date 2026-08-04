import React from 'react';
import { render, screen, fireEvent, waitFor, act } from '@testing-library/react';
import { expect, test, describe, vi, beforeEach } from 'vitest';
import { executeQuery, fetchResourceProperties } from '../api/queryApi';
import App from '../App';

// Mock the entire queryApi module
vi.mock('../api/queryApi', () => ({
  executeQuery: vi.fn(),
  fetchResourceProperties: vi.fn(),
}));

// Mock child components
vi.mock('../components/QueryInput', () => ({
  default: ({ onSubmit }: any) => (
    <button onClick={() => {
      console.log('QueryInput: onSubmit called');
      onSubmit('MATCH (n) RETURN n');
    }} data-testid="mock-query-input">
      Mock QueryInput
    </button>
  ),
}));

vi.mock('../components/ResultsDisplay', () => ({
  default: ({ result }: any) => {
    console.log('ResultsDisplay: Rendering with result:', result);
    return <div data-testid="results-display">{result}</div>;
  },
}));

vi.mock('../components/GraphVisualization', () => {
  return {
    default: React.forwardRef((props: any, ref: any) => {
      React.useImperativeHandle(ref, () => ({
        resetGraph: vi.fn(),
      }));
      return (
        <div data-testid="mock-graph-visualization">
          Mock GraphVisualization
          <button
            data-testid="mock-node-click"
            onClick={() => props.onNodeClick?.({ kind: 'Pod', id: '/subscriptions/1/resourceGroups/rg/pods/mypod', name: 'mypod' })}
          >
            Mock Node Click
          </button>
        </div>
      );
    }),
  };
});

describe('App Component', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    console.log('Test: beforeEach called');
  });

  test('renders child components', () => {
    console.log('Test: Rendering App component');
    render(<App />);

    expect(screen.getByText('Mock QueryInput')).toBeDefined();
    expect(screen.getByTestId('results-display')).toBeDefined();
    expect(screen.getByTestId('mock-graph-visualization')).toBeDefined();
    console.log('Test: Child components rendered successfully');
  });

  test('submits query and updates results', async () => {
    console.log('Test: Starting submit query test');
    // pkg/executor's real Data shape: keyed row_0, row_1, ... (not the old Kubernetes
    // Kind-keyed-array shape) -- each row is a plain object, not wrapped in an array.
    const mockQueryResult = {
      result: JSON.stringify({ row_0: { name: "test result", metadata: { managedFields: {} } } }),
      graph: JSON.stringify({ Nodes: [], Edges: [] }),
    };
    (executeQuery as jest.Mock).mockResolvedValue(mockQueryResult);
    console.log('Test: Mock query result set up');

    console.log('Test: Rendering App component');
    render(<App />);

    const queryInput = screen.getByTestId('mock-query-input');
    console.log('Test: Found query input');
    
    await act(async () => {
      console.log('Test: Clicking query input');
      fireEvent.click(queryInput);
    });

    console.log('Test: Waiting for executeQuery to be called');
    await waitFor(() => {
      expect(executeQuery).toHaveBeenCalledWith('MATCH (n) RETURN n');
    });
    console.log('Test: executeQuery was called');

    console.log('Test: Waiting for results to update');
    await waitFor(() => {
      const resultsDisplay = screen.getByTestId('results-display');
      console.log('Test: Current results display content:', resultsDisplay.textContent);
      expect(resultsDisplay.textContent).toContain('"name": "test result"');
    }, { timeout: 10000 });
    console.log('Test: Results updated successfully');
  }, 15000);

  test('filters managed fields when checkbox is checked', async () => {
    console.log('Test: Starting filter managed fields test');
    const mockQueryResult = {
      result: JSON.stringify({
        row_0: {
          name: "test result",
          metadata: {
            managedFields: { some: "data" },
            otherField: "should remain"
          },
          nestedObject: {
            metadata: {
              managedFields: { some: "nested data" },
              otherNestedField: "should also remain"
            }
          }
        }
      }),
      graph: JSON.stringify({ Nodes: [], Edges: [] }),
    };
    (executeQuery as jest.Mock).mockResolvedValue(mockQueryResult);

    render(<App />);

    // Submit a query
    const queryInput = screen.getByTestId('mock-query-input');
    await act(async () => {
      fireEvent.click(queryInput);
    });

    // Wait for results to appear and check if managedFields are filtered
    await waitFor(() => {
      const resultsDisplay = screen.getByTestId('results-display');
      expect(resultsDisplay.textContent).toContain('"otherField": "should remain"');
      expect(resultsDisplay.textContent).toContain('"otherNestedField": "should also remain"');
      expect(resultsDisplay.textContent).not.toContain('"managedFields"');
    }, { timeout: 3000 });

    console.log('Test: Filter managed fields test completed');
  });

  test('shows every row of a multi-row query result, not just the first', async () => {
    // Regression test: handleQuerySubmit used to assume Data was keyed by resource kind with
    // each value an array (the old Kubernetes shape), so it silently dropped every row of the
    // real backend's row_0/row_1/... shape -- the results panel always rendered "{}" for a
    // real, successful, non-empty query. This proves multiple rows from one query all survive.
    const mockQueryResult = {
      result: JSON.stringify({
        row_0: { v_name: 'vm1' },
        row_1: { v_name: 'vm2' },
        row_2: { v_name: 'vm3' },
      }),
      graph: JSON.stringify({ Nodes: [], Edges: [] }),
    };
    (executeQuery as jest.Mock).mockResolvedValue(mockQueryResult);

    render(<App />);

    const queryInput = screen.getByTestId('mock-query-input');
    await act(async () => {
      fireEvent.click(queryInput);
    });

    await waitFor(() => {
      const resultsDisplay = screen.getByTestId('results-display');
      expect(resultsDisplay.textContent).toContain('"vm1"');
      expect(resultsDisplay.textContent).toContain('"vm2"');
      expect(resultsDisplay.textContent).toContain('"vm3"');
      expect(resultsDisplay.textContent).not.toBe('{}');
    });
  });

  test('clicking a node fetches and displays resource properties', async () => {
    (fetchResourceProperties as jest.Mock).mockResolvedValue(
      JSON.stringify({ name: 'mypod', kind: 'Pod' })
    );

    render(<App />);

    const nodeClickButton = screen.getByTestId('mock-node-click');
    await act(async () => {
      fireEvent.click(nodeClickButton);
    });

    await waitFor(() => {
      expect(fetchResourceProperties).toHaveBeenCalledWith(
        'Pod',
        '/subscriptions/1/resourceGroups/rg/pods/mypod'
      );
    });

    await waitFor(() => {
      expect(screen.getByText('← Back to query results')).toBeDefined();
    });

    await waitFor(() => {
      const resultsDisplay = screen.getByTestId('results-display');
      expect(resultsDisplay.textContent).toContain('"name":"mypod"');
    });
  });
});