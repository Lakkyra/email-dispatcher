'use client';

import { useState, useEffect } from 'react';
import Link from 'next/link';
import { 
  Users, 
  Send, 
  CheckCircle2, 
  AlertTriangle, 
  Clock, 
  ArrowUpRight, 
  Play, 
  Pause,
  UploadCloud,
  FileCode2,
  RefreshCw
} from 'lucide-react';
import { 
  fetchStats, 
  fetchCampaigns, 
  fetchLogs, 
  launchCampaign, 
  pauseCampaign,
  Stats, 
  Campaign, 
  DispatchLog 
} from '@/lib/api';

export default function DashboardPage() {
  const [stats, setStats] = useState<Stats | null>(null);
  const [campaigns, setCampaigns] = useState<Campaign[]>([]);
  const [recentLogs, setRecentLogs] = useState<DispatchLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);

  const loadData = async () => {
    try {
      setRefreshing(true);
      const [s, c, l] = await Promise.all([
        fetchStats(),
        fetchCampaigns(),
        fetchLogs(8, 0),
      ]);
      setStats(s);
      setCampaigns(c.campaigns || []);
      setRecentLogs(l.logs || []);
    } catch (e) {
      console.error(e);
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  };

  useEffect(() => {
    loadData();
    const interval = setInterval(loadData, 3500);
    return () => clearInterval(interval);
  }, []);

  const handleToggleCampaign = async (c: Campaign) => {
    try {
      if (c.status === 'running') {
        await pauseCampaign(c.id);
      } else {
        await launchCampaign(c.id);
      }
      loadData();
    } catch (err: any) {
      alert(err.message || 'Action failed');
    }
  };

  const deliveryRate = stats && (stats.total_sent + stats.total_failed > 0)
    ? Math.round((stats.total_sent / (stats.total_sent + stats.total_failed)) * 100)
    : 100;

  return (
    <div className="p-8 max-w-7xl mx-auto space-y-8 w-full">
      {/* Top Header */}
      <div className="flex flex-col md:flex-row md:items-center justify-between gap-4">
        <div>
          <h1 className="text-3xl font-extrabold tracking-tight text-white flex items-center gap-3">
            Dispatcher Console
            <span className="text-xs font-semibold px-2.5 py-1 rounded-full bg-brand-500/20 text-brand-400 border border-brand-500/30">
              v1.0 Ready
            </span>
          </h1>
          <p className="text-sm text-slate-400 mt-1">
            Real-time multi-campaign orchestration, rate-limited queuing, and fault-tolerant dispatching.
          </p>
        </div>

        {/* Action Buttons */}
        <div className="flex items-center gap-3">
          <button
            onClick={() => loadData()}
            className="p-2.5 rounded-xl bg-surface-100/60 hover:bg-surface-100 border border-white/[0.08] text-slate-300 transition-all hover:text-white"
            title="Refresh"
          >
            <RefreshCw className={`w-4 h-4 ${refreshing ? 'animate-spin text-brand-400' : ''}`} />
          </button>
          <Link
            href="/contacts"
            className="flex items-center gap-2 px-4 py-2.5 rounded-xl bg-surface-100/80 hover:bg-surface-50 border border-white/[0.08] text-sm font-medium text-slate-200 transition-all hover:text-white"
          >
            <UploadCloud className="w-4 h-4 text-slate-400" />
            Import CSV
          </Link>
          <Link
            href="/campaigns"
            className="flex items-center gap-2 px-4 py-2.5 rounded-xl bg-gradient-to-r from-brand-600 to-accent-purple hover:from-brand-500 hover:to-accent-purple/90 text-sm font-semibold text-white shadow-glow-brand transition-all"
          >
            <Send className="w-4 h-4" />
            New Campaign
          </Link>
        </div>
      </div>

      {/* Metrics Grid */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-5">
        {/* Total Audience */}
        <div className="glass-card rounded-2xl p-5 relative overflow-hidden">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-slate-400 tracking-wider uppercase">Total Audience</span>
            <div className="w-9 h-9 rounded-xl bg-brand-500/10 border border-brand-500/20 flex items-center justify-center text-brand-400">
              <Users className="w-4 h-4" />
            </div>
          </div>
          <div className="mt-4 flex items-baseline gap-2">
            <span className="text-3xl font-bold font-mono text-white">
              {stats?.total_contacts ?? 0}
            </span>
            <span className="text-xs text-emerald-400 font-medium flex items-center">
              {stats?.active_contacts ?? 0} active
            </span>
          </div>
          <p className="text-xs text-slate-500 mt-2">Verified contacts ready for dispatch</p>
        </div>

        {/* Live Campaigns */}
        <div className="glass-card rounded-2xl p-5 relative overflow-hidden">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-slate-400 tracking-wider uppercase">Campaigns</span>
            <div className="w-9 h-9 rounded-xl bg-accent-purple/10 border border-accent-purple/20 flex items-center justify-center text-accent-purple">
              <Send className="w-4 h-4" />
            </div>
          </div>
          <div className="mt-4 flex items-baseline gap-2">
            <span className="text-3xl font-bold font-mono text-white">
              {stats?.total_campaigns ?? 0}
            </span>
            {stats?.running_campaigns ? (
              <span className="text-xs text-accent-rose font-medium flex items-center animate-pulse">
                ● {stats.running_campaigns} in progress
              </span>
            ) : (
              <span className="text-xs text-slate-400 font-medium">idle</span>
            )}
          </div>
          <p className="text-xs text-slate-500 mt-2">Active state machine orchestration</p>
        </div>

        {/* Delivered Emails */}
        <div className="glass-card rounded-2xl p-5 relative overflow-hidden">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-slate-400 tracking-wider uppercase">Delivered</span>
            <div className="w-9 h-9 rounded-xl bg-emerald-500/10 border border-emerald-500/20 flex items-center justify-center text-emerald-400">
              <CheckCircle2 className="w-4 h-4" />
            </div>
          </div>
          <div className="mt-4 flex items-baseline gap-2">
            <span className="text-3xl font-bold font-mono text-white">
              {stats?.total_sent ?? 0}
            </span>
            <span className="text-xs text-emerald-400 font-medium font-mono">
              {deliveryRate}% rate
            </span>
          </div>
          <p className="text-xs text-slate-500 mt-2">Confirmed SMTP delivery receipt</p>
        </div>

        {/* Bounces & Failures */}
        <div className="glass-card rounded-2xl p-5 relative overflow-hidden">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-slate-400 tracking-wider uppercase">Bounces & Retries</span>
            <div className="w-9 h-9 rounded-xl bg-rose-500/10 border border-rose-500/20 flex items-center justify-center text-rose-400">
              <AlertTriangle className="w-4 h-4" />
            </div>
          </div>
          <div className="mt-4 flex items-baseline gap-2">
            <span className="text-3xl font-bold font-mono text-white">
              {stats?.total_failed ?? 0}
            </span>
            {stats?.pending_retries ? (
              <span className="text-xs text-accent-amber font-medium">
                {stats.pending_retries} retrying
              </span>
            ) : (
              <span className="text-xs text-slate-400">0 queued</span>
            )}
          </div>
          <p className="text-xs text-slate-500 mt-2">Jitter backoff with DLQ protection</p>
        </div>
      </div>

      {/* Campaigns Overview & Progress */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-8">
        <div className="lg:col-span-2 space-y-4">
          <div className="flex items-center justify-between">
            <h2 className="text-lg font-bold text-white flex items-center gap-2">
              <Send className="w-4 h-4 text-brand-400" />
              Active Campaigns
            </h2>
            <Link href="/campaigns" className="text-xs text-brand-400 hover:text-brand-300 font-medium flex items-center gap-1">
              View all <ArrowUpRight className="w-3.5 h-3.5" />
            </Link>
          </div>

          {campaigns.length === 0 ? (
            <div className="glass-panel rounded-2xl p-8 text-center text-slate-400">
              No campaigns created yet. Click "New Campaign" to create your first dispatch!
            </div>
          ) : (
            <div className="space-y-3">
              {campaigns.slice(0, 5).map((c) => {
                const progress = c.total_recipients > 0
                  ? Math.min(100, Math.round(((c.sent_count + c.failed_count) / c.total_recipients) * 100))
                  : (c.status === 'completed' ? 100 : 0);

                const statusColor = {
                  draft: 'bg-slate-500/20 text-slate-300 border-slate-500/30',
                  scheduled: 'bg-amber-500/20 text-amber-300 border-amber-500/30',
                  running: 'bg-brand-500/20 text-brand-300 border-brand-500/30 animate-pulse',
                  paused: 'bg-rose-500/20 text-rose-300 border-rose-500/30',
                  completed: 'bg-emerald-500/20 text-emerald-300 border-emerald-500/30',
                  failed: 'bg-red-500/20 text-red-400 border-red-500/30',
                }[c.status] || 'bg-slate-500/20 text-slate-300';

                return (
                  <div key={c.id} className="glass-card rounded-xl p-5 space-y-3">
                    <div className="flex items-center justify-between">
                      <div>
                        <h3 className="font-semibold text-white text-base">{c.title}</h3>
                        <p className="text-xs text-slate-400 mt-0.5">
                          {c.total_recipients} Recipients • {c.sent_count} Sent • {c.failed_count} Failed
                        </p>
                      </div>

                      <div className="flex items-center gap-3">
                        <span className={`px-2.5 py-1 rounded-full text-xs font-semibold uppercase tracking-wider border ${statusColor}`}>
                          {c.status}
                        </span>

                        {(c.status === 'draft' || c.status === 'paused' || c.status === 'scheduled') && (
                          <button
                            onClick={() => handleToggleCampaign(c)}
                            className="p-2 rounded-lg bg-brand-600/30 hover:bg-brand-600 text-brand-300 hover:text-white border border-brand-500/30 transition-all"
                            title="Launch Campaign"
                          >
                            <Play className="w-3.5 h-3.5 fill-current" />
                          </button>
                        )}

                        {c.status === 'running' && (
                          <button
                            onClick={() => handleToggleCampaign(c)}
                            className="p-2 rounded-lg bg-rose-600/30 hover:bg-rose-600 text-rose-300 hover:text-white border border-rose-500/30 transition-all"
                            title="Pause Campaign"
                          >
                            <Pause className="w-3.5 h-3.5 fill-current" />
                          </button>
                        )}
                      </div>
                    </div>

                    {/* Progress Bar */}
                    <div className="w-full bg-slate-900 rounded-full h-2 overflow-hidden border border-white/[0.04]">
                      <div
                        className="h-full bg-gradient-to-r from-brand-500 to-accent-purple rounded-full transition-all duration-500"
                        style={{ width: `${progress}%` }}
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>

        {/* Live Dispatch Feed */}
        <div className="space-y-4">
          <div className="flex items-center justify-between">
            <h2 className="text-lg font-bold text-white flex items-center gap-2">
              <Clock className="w-4 h-4 text-emerald-400" />
              Live Audit Feed
            </h2>
            <Link href="/logs" className="text-xs text-brand-400 hover:text-brand-300 font-medium flex items-center gap-1">
              Audit log <ArrowUpRight className="w-3.5 h-3.5" />
            </Link>
          </div>

          <div className="glass-panel rounded-2xl p-4 space-y-2.5">
            {recentLogs.length === 0 ? (
              <p className="text-xs text-slate-500 py-6 text-center">No dispatch logs recorded yet.</p>
            ) : (
              recentLogs.map((log) => {
                const isSuccess = log.status === 'sent';
                const isRetrying = log.status === 'retrying';
                return (
                  <div key={log.id} className="p-2.5 rounded-lg bg-surface-100/50 border border-white/[0.04] text-xs flex items-center justify-between">
                    <div className="min-w-0 flex-1 pr-2">
                      <div className="flex items-center gap-2">
                        <span className={`w-2 h-2 rounded-full flex-shrink-0 ${
                          isSuccess ? 'bg-emerald-400 glow-badge-emerald' : isRetrying ? 'bg-amber-400' : 'bg-rose-400 glow-badge-rose'
                        }`} />
                        <span className="font-mono text-slate-200 truncate">{log.contact_id}</span>
                      </div>
                      {log.last_error && (
                        <p className="text-[11px] text-rose-400/90 truncate mt-0.5 pl-4">
                          {log.last_error}
                        </p>
                      )}
                    </div>
                    <span className="text-[10px] font-mono text-slate-500 flex-shrink-0">
                      {new Date(log.created_at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })}
                    </span>
                  </div>
                );
              })
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
