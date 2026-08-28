'use client';

import './globals.css';
import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { 
  LayoutDashboard, 
  Send, 
  Users, 
  Layers, 
  FileCode2, 
  ScrollText, 
  Zap, 
  ShieldCheck,
  Radio
} from 'lucide-react';
import { useState, useEffect } from 'react';
import { fetchStats, Stats } from '@/lib/api';

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const pathname = usePathname();
  const [stats, setStats] = useState<Stats | null>(null);

  useEffect(() => {
    const load = async () => {
      try {
        const s = await fetchStats();
        setStats(s);
      } catch (e) {
        // backend might be temporarily offline
      }
    };
    load();
    const timer = setInterval(load, 4000);
    return () => clearInterval(timer);
  }, []);

  const navItems = [
    { href: '/', label: 'Overview', icon: LayoutDashboard },
    { href: '/campaigns', label: 'Campaigns', icon: Send, badge: stats?.running_campaigns ? `${stats.running_campaigns} Live` : undefined },
    { href: '/contacts', label: 'Contacts', icon: Users, count: stats?.total_contacts },
    { href: '/segments', label: 'Segments', icon: Layers, count: stats?.total_segments },
    { href: '/templates', label: 'Templates', icon: FileCode2, count: stats?.total_templates },
    { href: '/logs', label: 'Delivery Logs', icon: ScrollText, badge: stats?.pending_retries ? `${stats.pending_retries} Retrying` : undefined },
  ];

  return (
    <html lang="en" className="dark">
      <body className="bg-background text-slate-100 flex min-h-screen">
        {/* Sidebar */}
        <aside className="w-64 border-r border-white/[0.07] bg-surface-200/50 backdrop-blur-xl flex flex-col flex-shrink-0 z-20">
          {/* Logo & Brand */}
          <div className="p-6 border-b border-white/[0.06] flex items-center gap-3">
            <div className="w-10 h-10 rounded-xl bg-gradient-to-tr from-brand-600 to-accent-purple flex items-center justify-center shadow-glow-brand">
              <Zap className="w-5 h-5 text-white" />
            </div>
            <div>
              <h1 className="font-bold text-lg leading-tight tracking-tight bg-clip-text text-transparent bg-gradient-to-r from-white via-slate-200 to-slate-400">
                DispatchFlow
              </h1>
              <p className="text-xs text-brand-400 font-medium">Enterprise Mail Engine</p>
            </div>
          </div>

          {/* Navigation Items */}
          <nav className="flex-1 px-3 py-5 space-y-1.5 overflow-y-auto">
            {navItems.map((item) => {
              const isActive = pathname === item.href || (item.href !== '/' && pathname?.startsWith(item.href));
              const Icon = item.icon;
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  className={`flex items-center justify-between px-3.5 py-2.5 rounded-xl font-medium text-sm transition-all duration-200 ${
                    isActive
                      ? 'bg-brand-600 text-white shadow-glow-brand font-semibold'
                      : 'text-slate-400 hover:text-slate-100 hover:bg-white/[0.04]'
                  }`}
                >
                  <div className="flex items-center gap-3">
                    <Icon className={`w-4 h-4 ${isActive ? 'text-white' : 'text-slate-400'}`} />
                    <span>{item.label}</span>
                  </div>
                  {item.badge && (
                    <span className="text-[10px] font-semibold px-2 py-0.5 rounded-full bg-accent-rose text-white uppercase tracking-wider animate-pulse">
                      {item.badge}
                    </span>
                  )}
                  {item.count !== undefined && !item.badge && (
                    <span className="text-xs text-slate-500 font-mono">
                      {item.count}
                    </span>
                  )}
                </Link>
              );
            })}
          </nav>

          {/* System Health Footer */}
          <div className="p-4 border-t border-white/[0.06] bg-surface-300/40">
            <div className="space-y-2 text-xs">
              <div className="flex items-center justify-between">
                <span className="text-slate-400 flex items-center gap-1.5">
                  <ShieldCheck className="w-3.5 h-3.5 text-emerald-400" />
                  Circuit Breaker
                </span>
                <span className={`px-2 py-0.5 rounded-md font-mono text-[11px] font-semibold ${
                  stats?.circuit_breaker === 'closed'
                    ? 'bg-emerald-500/10 text-emerald-400 border border-emerald-500/20'
                    : 'bg-rose-500/10 text-rose-400 border border-rose-500/20'
                }`}>
                  {stats?.circuit_breaker ? stats.circuit_breaker.toUpperCase() : 'HEALTHY'}
                </span>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-slate-400 flex items-center gap-1.5">
                  <Radio className="w-3.5 h-3.5 text-brand-400 animate-pulse" />
                  Background Scheduler
                </span>
                <span className="text-slate-300 font-mono">ACTIVE (15s)</span>
              </div>
            </div>
          </div>
        </aside>

        {/* Main Content Area */}
        <main className="flex-1 flex flex-col min-w-0 overflow-y-auto bg-gradient-to-b from-[#0a0f1d] via-[#080c14] to-[#060910]">
          {children}
        </main>
      </body>
    </html>
  );
}
