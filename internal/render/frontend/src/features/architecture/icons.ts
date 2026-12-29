import {
  AppWindow, Archive, Box, BrainCircuit, Briefcase, Cable, ChartColumn, CircleCheck,
  Cloud, Code, Cog, Cpu, Database, File, FileText, Folder, GitBranch, Globe,
  HardDrive, Laptop, Layers, Lock, Mail, MessageSquare, Monitor, Network, Package,
  Printer, Radio, RefreshCw, Router, ScanEye, Search, Server, Settings, Shield,
  Smartphone, Table, Terminal, Truck, User, Users, Webhook, Wifi, Workflow,
  type LucideIcon,
} from 'lucide-react'

// Keep imports static so the offline bundle only includes the selected artwork.
export const symbols: Record<string, LucideIcon> = {
  'app-window': AppWindow, archive: Archive, box: Box, 'brain-circuit': BrainCircuit,
  briefcase: Briefcase, cable: Cable, 'chart-column': ChartColumn, 'circle-check': CircleCheck,
  cloud: Cloud, code: Code, cog: Cog, cpu: Cpu, database: Database, file: File,
  'file-text': FileText, folder: Folder, 'git-branch': GitBranch, globe: Globe,
  'hard-drive': HardDrive, laptop: Laptop, layers: Layers, lock: Lock, mail: Mail,
  'message-square': MessageSquare, monitor: Monitor, network: Network, package: Package,
  printer: Printer, radio: Radio, 'refresh-cw': RefreshCw, router: Router, 'scan-eye': ScanEye,
  search: Search, server: Server, settings: Settings, shield: Shield, smartphone: Smartphone,
  table: Table, terminal: Terminal, truck: Truck, user: User, users: Users,
  webhook: Webhook, wifi: Wifi, workflow: Workflow,
}
