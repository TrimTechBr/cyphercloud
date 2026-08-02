import React from 'react';
import { render, fireEvent, screen } from '@testing-library/react';
import { expect, test, describe, vi, beforeEach } from 'vitest';
import QueryInput from '../QueryInput';

// Mock fetch globally
const mockFetch = vi.fn();
globalThis.fetch = mockFetch as unknown as typeof fetch;

describe('QueryInput Component', () => {
  beforeEach(() => {
    // Reset all mocks before each test
    vi.clearAllMocks();

    // Setup default mock for the dry-run config API
    mockFetch.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ dryRun: false })
    });
  });

  test('submits query when button is clicked', () => {
    const mockOnSubmit = vi.fn();
    render(
      <QueryInput
        onSubmit={mockOnSubmit}
        isLoading={false}
        queryStatus={null}
        isHistoryModalOpen={false}
        setIsHistoryModalOpen={() => {}}
        isPanelOpen={true}
      />
    );

    const textarea = screen.getByPlaceholderText('Your Cyphernetes query here...');
    fireEvent.change(textarea, { target: { value: 'MATCH (n) RETURN n' } });

    const submitButton = screen.getByText('Execute Query');
    fireEvent.click(submitButton);

    expect(mockOnSubmit).toHaveBeenCalledWith('MATCH (n) RETURN n', null);
  });

  test('disables submit button when loading', () => {
    render(
      <QueryInput
        onSubmit={() => {}}
        isLoading={true}
        queryStatus={null}
        isHistoryModalOpen={false}
        setIsHistoryModalOpen={() => {}}
        isPanelOpen={true}
      />
    );

    const submitButton = screen.getByText('Executing...');
    expect(submitButton).toBeDisabled();
  });
});
