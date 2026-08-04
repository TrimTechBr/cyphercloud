import { describe, test, expect } from 'vitest';
import { iconUrlForKind, colorForKind } from '../azureIcons';

describe('azureIcons', () => {
  test('returns the icon URL for a known kind', () => {
    expect(iconUrlForKind('Microsoft.Compute/virtualMachines')).toBe('/icons/azure/vm.svg');
    expect(iconUrlForKind('Microsoft.ContainerService/managedClusters')).toBe('/icons/azure/aks.svg');
    expect(iconUrlForKind('Microsoft.Resources/subscriptions/resourceGroups')).toBe('/icons/azure/resourcegroup.svg');
  });

  test('is case-insensitive', () => {
    expect(iconUrlForKind('microsoft.compute/virtualmachines')).toBe('/icons/azure/vm.svg');
  });

  test('returns null for an unmapped kind', () => {
    expect(iconUrlForKind('Microsoft.Something/unmapped')).toBeNull();
  });

  test('returns a color for a known kind', () => {
    expect(colorForKind('Microsoft.Compute/virtualMachines')).toMatch(/^#[0-9a-fA-F]{6}$/);
  });

  test('returns the same default color for every unmapped kind', () => {
    const a = colorForKind('Microsoft.Something/unmapped');
    const b = colorForKind('Microsoft.SomethingElse/alsoUnmapped');
    expect(a).toBe(b);
  });
});
