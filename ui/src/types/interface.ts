export type InterfaceState = 'not_installed' | 'installed' | 'open' | 'closed';

export interface InterfaceInfo {
  name: string;
  system_name: string;
  ip_address: string;
  netmask: string;
  route_interface: string;
  state: InterfaceState;
  log_count: number;
  ifconfig_info?: string;
}

export interface LogEntry {
  timestamp: string;
  type: string;
  source: string;
  destination: string;
  protocol: string;
  message: string;
}

export interface ApiResponse {
  success: boolean;
  message?: string;
  error?: string;
  interfaces?: InterfaceInfo[];
  logs?: LogEntry[];
}
