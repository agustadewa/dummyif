import {useEffect, useState} from 'react';
import {Button} from '@/components/ui/button';
import {Card, CardContent, CardHeader, CardTitle} from '@/components/ui/card';
import {Badge} from '@/components/ui/badge';
import {Alert, AlertDescription} from '@/components/ui/alert';
import {Input} from '@/components/ui/input';
import {Select, SelectContent, SelectItem, SelectTrigger, SelectValue} from '@/components/ui/select';
import {Table, TableBody, TableCell, TableHead, TableHeader, TableRow,} from '@/components/ui/table';
import {Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,} from '@/components/ui/dialog';
import {AlertCircle, FileText, Moon, Network, Plus, Power, PowerOff, RefreshCw, Sun, Trash2} from 'lucide-react';
import {interfaceApi} from './api/interface';
import type {InterfaceInfo, LogEntry} from './types/interface';

function App() {
	const [interfaces, setInterfaces] = useState<InterfaceInfo[]>([]);
	const [loading, setLoading] = useState(false);
	const [error, setError] = useState<string | null>(null);
	const [message, setMessage] = useState<string | null>(null);
	const [darkMode, setDarkMode] = useState(true);

	// Form state
	const [newInterfaceName, setNewInterfaceName] = useState('');
	const [newInterfaceIP, setNewInterfaceIP] = useState('10.0.99.1');
	const [newInterfaceNetmask, setNewInterfaceNetmask] = useState('255.255.255.0');
	const [newInterfaceRouteInterface, setNewInterfaceRouteInterface] = useState('');

	// Logs modal state
	const [logsModalOpen, setLogsModalOpen] = useState(false);
	const [selectedInterface, setSelectedInterface] = useState<string | null>(null);
	const [logs, setLogs] = useState<LogEntry[]>([]);

	// Available interfaces for route selection
	const [availableInterfaces, setAvailableInterfaces] = useState<Array<{name: string, ip: string, flags: string}>>([]);

	// Apply dark mode to document
	useEffect(() => {
		if (darkMode) {
			document.documentElement.classList.add('dark');
		} else {
			document.documentElement.classList.remove('dark');
		}
	}, [darkMode]);

	// Fetch available interfaces on mount
	useEffect(() => {
		fetchAvailableInterfaces();
	}, []);

	const fetchAvailableInterfaces = async () => {
		try {
			const response = await fetch('/api/settings/available-interfaces');
			const data = await response.json();
			if (data.success) {
				setAvailableInterfaces(data.interfaces || []);
			}
		} catch (err) {
			console.error('Failed to fetch available interfaces:', err);
		}
	};

	const fetchStatus = async () => {
		try {
			const response = await interfaceApi.getStatus();
			if (response.success && response.interfaces) {
				setInterfaces(response.interfaces);
				setError(null);
			}
		} catch (err) {
			setError('Failed to fetch status');
			console.error(err);
		}
	};

	const fetchLogs = async (name: string) => {
		try {
			const response = await interfaceApi.getLogs(name);
			if (response.success && response.logs) {
				setLogs(response.logs);
			}
		} catch (err) {
			console.error('Failed to fetch logs:', err);
		}
	};

	useEffect(() => {
		fetchStatus();
		const interval = setInterval(fetchStatus, 2000);
		return () => clearInterval(interval);
	}, []);

	useEffect(() => {
		if (logsModalOpen && selectedInterface) {
			fetchLogs(selectedInterface);
			const interval = setInterval(() => fetchLogs(selectedInterface), 1000);
			return () => clearInterval(interval);
		}
	}, [logsModalOpen, selectedInterface]);

	const handleInstall = async () => {
		if (!newInterfaceName || !newInterfaceIP) {
			setError('Please provide both name and IP address');
			return;
		}

		setLoading(true);
		setError(null);
		setMessage(null);
		try {
			const response = await interfaceApi.install(
				newInterfaceName,
				newInterfaceIP,
				newInterfaceNetmask,
				newInterfaceRouteInterface
			);
			if (response.success) {
				setMessage(response.message || 'Interface installed successfully');
				if (response.interfaces) {
					setInterfaces(response.interfaces);
				}
				setNewInterfaceName('');
				setNewInterfaceIP('10.0.99.1');
				setNewInterfaceNetmask('255.255.255.0');
				setNewInterfaceRouteInterface('');
			} else {
				setError(response.error || 'Failed to install interface');
			}
		} catch (err) {
			setError('Failed to install interface');
			console.error(err);
		} finally {
			setLoading(false);
		}
	};

	const handleUninstall = async (name: string) => {
		setLoading(true);
		setError(null);
		setMessage(null);
		try {
			const response = await interfaceApi.uninstall(name);
			if (response.success) {
				setMessage(response.message || 'Interface uninstalled successfully');
				if (response.interfaces) {
					setInterfaces(response.interfaces);
				}
			} else {
				setError(response.error || 'Failed to uninstall interface');
			}
		} catch (err) {
			setError('Failed to uninstall interface');
			console.error(err);
		} finally {
			setLoading(false);
		}
	};

	const handleOpen = async (name: string) => {
		setLoading(true);
		setError(null);
		setMessage(null);
		try {
			const response = await interfaceApi.open(name);
			if (response.success) {
				setMessage(response.message || 'Interface opened successfully');
				if (response.interfaces) {
					setInterfaces(response.interfaces);
				}
			} else {
				setError(response.error || 'Failed to open interface');
			}
		} catch (err) {
			setError('Failed to open interface');
			console.error(err);
		} finally {
			setLoading(false);
		}
	};

	const handleClose = async (name: string) => {
		setLoading(true);
		setError(null);
		setMessage(null);
		try {
			const response = await interfaceApi.close(name);
			if (response.success) {
				setMessage(response.message || 'Interface closed successfully');
				if (response.interfaces) {
					setInterfaces(response.interfaces);
				}
			} else {
				setError(response.error || 'Failed to close interface');
			}
		} catch (err) {
			setError('Failed to close interface');
			console.error(err);
		} finally {
			setLoading(false);
		}
	};

	const handleShowLogs = (name: string) => {
		setSelectedInterface(name);
		setLogsModalOpen(true);
	};

	const getStateBadge = (state: string) => {
		switch (state) {
			case 'open':
				return <Badge className="bg-green-600 hover:bg-green-700 text-white">Delivering</Badge>;
			case 'closed':
				return <Badge className="bg-red-600 hover:bg-red-700 text-white">Stopped</Badge>;
			case 'installed':
				return <Badge className="bg-yellow-600 hover:bg-yellow-700 text-white">Installed</Badge>;
			default:
				return <Badge variant="secondary">{state}</Badge>;
		}
	};

	const getDirectionBadge = (direction: string) => {
		switch (direction) {
			case 'inbound':
				return <Badge className="bg-blue-600 hover:bg-blue-700 text-white">Inbound</Badge>;
			case 'outbound':
				return <Badge className="bg-purple-600 hover:bg-purple-700 text-white">Outbound</Badge>;
			default:
				return <Badge variant="secondary">{direction}</Badge>;
		}
	};

	const getLogTypeBadge = (protocol: string) => {
		switch (protocol.toUpperCase()) {
			case 'HTTP':
				return <Badge className="bg-orange-600 hover:bg-orange-700 text-white">HTTP</Badge>;
			case 'HTTPS':
				return <Badge className="bg-green-700 hover:bg-green-800 text-white">HTTPS</Badge>;
			case 'DNS':
				return <Badge className="bg-cyan-600 hover:bg-cyan-700 text-white">DNS</Badge>;
			case 'PING':
			case 'ICMP':
				return <Badge className="bg-pink-600 hover:bg-pink-700 text-white">PING</Badge>;
			case 'TCP':
				return <Badge className="bg-indigo-600 hover:bg-indigo-700 text-white">TCP</Badge>;
			case 'UDP':
				return <Badge className="bg-violet-600 hover:bg-violet-700 text-white">UDP</Badge>;
			case 'TELNET':
				return <Badge className="bg-amber-600 hover:bg-amber-700 text-white">TELNET</Badge>;
			case 'SSH':
				return <Badge className="bg-teal-600 hover:bg-teal-700 text-white">SSH</Badge>;
			case 'FTP':
				return <Badge className="bg-lime-600 hover:bg-lime-700 text-white">FTP</Badge>;
			case 'SMTP':
				return <Badge className="bg-rose-600 hover:bg-rose-700 text-white">SMTP</Badge>;
			default:
				return <Badge variant="outline">{protocol}</Badge>;
		}
	};

	return (
		<div className="min-h-screen bg-background p-6">
			<div className="max-w-6xl mx-auto space-y-4">
				{/* Header */}
				<div className="flex items-center justify-between mb-6">
					<div className="flex items-center gap-3">
						<Network className="w-8 h-8"/>
						<div>
							<h1 className="text-2xl font-bold">DummyIF Manager</h1>
						</div>
					</div>
					<div className="flex gap-2">
						<Button
							variant="outline"
							size="sm"
							onClick={() => setDarkMode(!darkMode)}
							title={darkMode ? "Light Mode" : "Dark Mode"}
						>
							{darkMode ? <Sun className="w-4 h-4"/> : <Moon className="w-4 h-4"/>}
						</Button>
					</div>
				</div>

				{/* Messages */}
				{error && (
					<Alert variant="destructive">
						<AlertCircle className="h-4 w-4"/>
						<AlertDescription>{error}</AlertDescription>
					</Alert>
				)}
				{message && (
					<Alert>
						<AlertDescription>{message}</AlertDescription>
					</Alert>
				)}

				{/* Create Interface Form */}
				<Card>
					<CardHeader className="pb-3">
						<CardTitle className="flex items-center gap-2 text-lg">
							<Plus className="w-4 h-4"/>
							Create New Interface
						</CardTitle>
					</CardHeader>
					<CardContent>
						<div className="grid grid-cols-2 gap-3 mb-3">
							<Input
								placeholder="Interface Name"
								value={newInterfaceName}
								onChange={(e) => setNewInterfaceName(e.target.value)}
							/>
							<Input
								placeholder="IP Address (e.g., 10.0.99.1)"
								value={newInterfaceIP}
								onChange={(e) => setNewInterfaceIP(e.target.value)}
							/>
							<Input
								placeholder="Netmask (default: 255.255.255.0)"
								value={newInterfaceNetmask}
								onChange={(e) => setNewInterfaceNetmask(e.target.value)}
							/>
							<Select
								value={newInterfaceRouteInterface}
								onValueChange={setNewInterfaceRouteInterface}
							>
								<SelectTrigger>
									<SelectValue placeholder="Route via (optional)" />
								</SelectTrigger>
								<SelectContent>
									{availableInterfaces.map((iface) => (
										<SelectItem key={iface.name} value={iface.name}>
											<span className="font-mono font-semibold">{iface.name}</span>
											{iface.ip && (
												<span className="text-xs text-muted-foreground ml-2">({iface.ip})</span>
											)}
										</SelectItem>
									))}
								</SelectContent>
							</Select>
						</div>
						<Button
							onClick={handleInstall}
							disabled={loading || !newInterfaceName || !newInterfaceIP}
							className="w-full"
						>
							<Plus className="w-4 h-4 mr-2"/>
							Install Interface
						</Button>
					</CardContent>
				</Card>

				{/* Interfaces Table */}
				<Card>
					<CardHeader className="pb-3">
						<div className="flex items-center justify-between">
							<CardTitle className="text-lg">Network Interfaces</CardTitle>
							<Button
								variant="outline"
								size="sm"
								onClick={fetchStatus}
							>
								<RefreshCw className="w-3 h-3 mr-1"/>
								Refresh
							</Button>
						</div>
					</CardHeader>
					<CardContent>
						{interfaces.length === 0 ? (
							<div className="text-center py-8 text-muted-foreground text-sm">
								No interfaces created yet.
							</div>
						) : (
							<Table>
								<TableHeader>
									<TableRow>
										<TableHead>Name</TableHead>
										<TableHead>System</TableHead>
										<TableHead>IP/Netmask</TableHead>
										<TableHead>Route Via</TableHead>
										<TableHead>State</TableHead>
										<TableHead>Logs</TableHead>
										<TableHead className="text-right">Actions</TableHead>
									</TableRow>
								</TableHeader>
								<TableBody>
									{interfaces.map((iface) => (
										<TableRow key={iface.name}>
											<TableCell className="font-medium">{iface.name}</TableCell>
											<TableCell className="font-mono text-xs">{iface.system_name}</TableCell>
											<TableCell className="font-mono text-xs">
												{iface.ip_address}/{iface.netmask}
											</TableCell>
											<TableCell className="font-mono text-xs">{iface.route_interface}</TableCell>
											<TableCell>{getStateBadge(iface.state)}</TableCell>
											<TableCell>
												<Button
													variant="ghost"
													size="sm"
													onClick={() => handleShowLogs(iface.name)}
												>
													<FileText className="w-3 h-3 mr-1"/>
													{iface.log_count}
												</Button>
											</TableCell>
											<TableCell className="text-right">
												<div className="flex gap-2 justify-end">
													{iface.state === 'closed' && (
														<Button
															size="sm"
															onClick={() => handleOpen(iface.name)}
															disabled={loading}
														>
															<Power className="w-4 h-4"/>
														</Button>
													)}
													{iface.state === 'open' && (
														<Button
															size="sm"
															variant="secondary"
															onClick={() => handleClose(iface.name)}
															disabled={loading}
														>
															<PowerOff className="w-4 h-4"/>
														</Button>
													)}
													<Button
														size="sm"
														variant="destructive"
														onClick={() => handleUninstall(iface.name)}
														disabled={loading}
													>
														<Trash2 className="w-4 h-4"/>
													</Button>
												</div>
											</TableCell>
										</TableRow>
									))}
								</TableBody>
							</Table>
						)}
					</CardContent>
				</Card>

				{/* Logs Modal */}
				<Dialog open={logsModalOpen} onOpenChange={setLogsModalOpen}>
					<DialogContent className="max-w-4xl max-h-[80vh]">
						<DialogHeader>
							<DialogTitle>
								Logs: {selectedInterface}
							</DialogTitle>
							<DialogDescription>
								Real-time packet logs
							</DialogDescription>
						</DialogHeader>
						<div className="overflow-auto max-h-[60vh]">
							{logs.length === 0 ? (
								<div className="text-center py-8 text-muted-foreground">
									No logs yet.
								</div>
							) : (
								<div className="space-y-2">
									{logs.slice().reverse().map((log, idx) => (
										<div key={idx} className="p-3 rounded border">
											<div className="flex items-center gap-2 mb-1">
												{getDirectionBadge(log.type)}
												{getLogTypeBadge(log.protocol)}
												<span className="text-xs text-muted-foreground">
                          {new Date(log.timestamp).toLocaleTimeString()}
                        </span>
											</div>
											<div className="text-sm">
												{log.source} → {log.destination}
											</div>
										</div>
									))}
								</div>
							)}
						</div>
					</DialogContent>
				</Dialog>



			</div>
		</div>
	);
}

export default App;
