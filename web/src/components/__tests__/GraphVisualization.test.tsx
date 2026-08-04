import React from 'react';
import { render } from '@testing-library/react';
import { expect, test, describe, beforeEach, vi } from 'vitest';
import GraphVisualization from '../GraphVisualization';

let lastGraphDataProp: any = null;

vi.mock('react-force-graph-2d', () => ({
  __esModule: true,
  default: React.forwardRef((props: any, ref: any) => {
    lastGraphDataProp = props.graphData;
    return <div ref={ref}>Mock ForceGraph2D</div>;
  }),
}));

describe('GraphVisualization Component', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    lastGraphDataProp = null;
  });

  test('renders GraphVisualization component', () => {
    const { getByTestId } = render(
      <GraphVisualization data={null} onNodeHover={() => {}} />
    );
    expect(getByTestId('graph-container')).toBeDefined();
  });

  test('matches links to nodes by full resource Id, not Kind/Name', () => {
    const graphJson = JSON.stringify({
      Nodes: [
        { Id: '/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1', Kind: 'Microsoft.Compute/virtualMachines', Name: 'vm1' },
        { Id: '/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Network/networkInterfaces/vm1-nic', Kind: 'Microsoft.Network/networkInterfaces', Name: 'vm1-nic' },
      ],
      Edges: [
        {
          From: '/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1',
          To: '/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Network/networkInterfaces/vm1-nic',
          Type: 'CONTAINS',
        },
      ],
    });

    render(<GraphVisualization data={graphJson} onNodeHover={() => {}} />);

    expect(lastGraphDataProp).not.toBeNull();
    expect(lastGraphDataProp.nodes).toHaveLength(2);
    expect(lastGraphDataProp.links).toHaveLength(1);

    const vmNode = lastGraphDataProp.nodes.find((n: any) => n.name === 'vm1');
    expect(vmNode.id).toBe('/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1');

    // The regression this guards against: before the fix, neighbors/links stayed empty
    // because the node/link matching never found either endpoint.
    expect(vmNode.neighbors).toHaveLength(1);
    expect(vmNode.links).toHaveLength(1);
  });
});
