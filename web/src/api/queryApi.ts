// This is a mock API for now. In a real application, this would make HTTP requests to your backend.

export interface QueryResponse {
  result: string;
  graph: string;
  error?: string;
}

export async function fetchResourceProperties(kind: string, id: string): Promise<string> {
  const response = await fetch(`/api/resource?kind=${encodeURIComponent(kind)}&id=${encodeURIComponent(id)}`);

  if (!response.ok) {
    const data = await response.json();
    throw new Error(data.error || `Failed to fetch resource properties (status ${response.status})`);
  }

  return response.text();
}

export async function executeQuery(query: string): Promise<QueryResponse> {
  const response = await fetch('/api/query', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({ query }),
  });

  if (!response.ok) {
    const data = await response.json();
    throw new Error(data.error);
  }

  const data = await response.json();

  return data;
}