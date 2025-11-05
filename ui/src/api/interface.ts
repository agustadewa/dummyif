import type {ApiResponse} from '../types/interface';

const API_BASE = '/api/interface';

export const interfaceApi = {
  install: async (name: string, ipAddress: string, netmask?: string, routeInterface?: string): Promise<ApiResponse> => {
    const response = await fetch(`${API_BASE}/install`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({
        name,
        ip_address: ipAddress,
        netmask: netmask || undefined,
        route_interface: routeInterface || undefined,
      }),
    });
    return response.json();
  },

  uninstall: async (name: string): Promise<ApiResponse> => {
    const response = await fetch(`${API_BASE}/uninstall`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ name }),
    });
    return response.json();
  },

  open: async (name: string): Promise<ApiResponse> => {
    const response = await fetch(`${API_BASE}/open`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ name }),
    });
    return response.json();
  },

  close: async (name: string): Promise<ApiResponse> => {
    const response = await fetch(`${API_BASE}/close`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ name }),
    });
    return response.json();
  },

  getStatus: async (): Promise<ApiResponse> => {
    const response = await fetch(`${API_BASE}/status`);
    return response.json();
  },

  getLogs: async (name: string): Promise<ApiResponse> => {
    const response = await fetch(`${API_BASE}/logs/${name}`);
    return response.json();
  },
};
