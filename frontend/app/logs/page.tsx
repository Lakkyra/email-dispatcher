'use client';

import { useState, useEffect } from 'react';
import { 
  ScrollText, 
  RefreshCw, 
  CheckCircle2, 
  AlertTriangle, 
  Clock, 
  Send, 
  RotateCw 
} from 'lucide-react';
import { fetchLogs, fetchCampaigns, DispatchLog, Campaign } from '@/lib/api';

export default function LogsPage() {
  const [logs, setLogs] = useState<DispatchLog[]>([]);
  const [total, setTotal] = useState(0);
  const [campaigns, setCampaigns] = useState<Campaign[]>([]);
  const [statusFilter, setStatusFilter] = useState('');
  const [campaignFilter, setCampaignFilter] = useState('');
  const [loading, setLoading] = useState(true);

  const load = async () => {
    try {
      setLoading(true);
      const [l, c] = await Promise.all([
        fetchLogs(100, 0, campaignFilter, statusFilter),
        fetchCampaigns(),
      ]);
      setLogs(l.logs || []);
      setTotal(l.total || 0);
      setCampaigns(c.campaigns || []);
    } catch (err) {
      console.error(err);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
    const timer = setInterval(load, 3500);
    return () => clearInterval(timer);
  }, [statusFilter, campaignFilter]);

  return (
    <div className="p-8 max-w-7xl mx-auto space-y-8 w-full">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-white flex items-center gap-2">
            <ScrollText className="w-6 h-6 text-brand-400" />
            Delivery Audit Logs
          </h1>
          <p className="text-sm text-slate-400 mt-1">
            Real-time SMTP dispatch receipts, error classification, and retry schedules.
          </p>
        </div>

        <div className="flex items-center gap-3">
          <select
            value={campaignFilter}
            onChange={(e) => setCampaignFilter(e.target.value)}
            className="glass-input px-3 py-2 rounded-xl text-sm font-medium"
          >
            <option value="">All Campaigns</option>
            {campaigns.map((c) => (
              <option key={c.id} value={c.id}>{c.title}</option>
            ))}
          </select>

          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            className="glass-input px-3 py-2 rounded-xl text-sm font-medium"
          >
            <option value="">All Statuses</option>
            <option value="sent">Sent (Delivered)</option>
            <option value="failed">Failed (Bounced)</option>
            <option value="retrying">Retrying (Soft Bounce)</option>
            <option value="queued">Queued</option>
          </select>

          <button
            onClick={() => load()}
            className="p-2.5 rounded-xl bg-surface-100/70 hover:bg-surface-50 border border-white/[0.08] text-slate-300 hover:text-white transition-all"
            title="Refresh logs"
          >
            <RefreshCw className="w-4 h-4" />
          </button>
        </div>
      </div>

      {/* Logs Table */}
      <div className="glass-panel rounded-2xl overflow-hidden border border-white/[0.08]">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="bg-surface-300/60 border-b border-white/[0.06] text-xs font-semibold text-slate-400 uppercase tracking-wider">
              <tr>
                <th className="py-3.5 px-5">Status</th>
                <th className="py-3.5 px-5">Contact ID / Recipient</th>
                <th className="py-3.5 px-5">Attempts</th>
                <th className="py-3.5 px-5">Error / Diagnostic Message</th>
                <th className="py-3.5 px-5">Next Retry</th>
                <th className="py-3.5 px-5 text-right">Timestamp</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-white/[0.04] font-medium text-slate-200">
              {logs.length === 0 ? (
                <tr>
                  <td colSpan={6} className="py-8 text-center text-xs text-slate-500">
                    No dispatch logs match the selected filter.
                  </td>
                </tr>
              ) : (
                logs.map((l) => {
                  const statusPill = {
                    sent: 'bg-emerald-500/10 text-emerald-400 border-emerald-500/20',
                    failed: 'bg-rose-500/10 text-rose-400 border-rose-500/20',
                    retrying: 'bg-amber-500/10 text-amber-400 border-amber-500/20',
                    queued: 'bg-slate-500/10 text-slate-400 border-slate-500/20',
                    sending: 'bg-brand-500/10 text-brand-400 border-brand-500/20 animate-pulse',
                  }[l.status] || 'bg-slate-500/10 text-slate-400';

                  return (
                    <tr key={l.id} className="hover:bg-white/[0.02] transition-colors">
                      <td className="py-3.5 px-5">
                        <span className={`px-2.5 py-0.5 rounded-full text-xs font-semibold uppercase tracking-wider border ${statusPill}`}>
                          {l.status}
                        </span>
                      </td>
                      <td className="py-3.5 px-5 font-mono text-slate-300">
                        {l.contact_id}
                      </td>
                      <td className="py-3.5 px-5 font-mono text-slate-400">
                        {l.attempts}
                      </td>
                      <td className="py-3.5 px-5 max-w-md">
                        {l.last_error ? (
                          <span className="text-xs text-rose-300 font-mono line-clamp-2" title={l.last_error}>
                            {l.last_error}
                          </span>
                        ) : (
                          <span className="text-xs text-slate-500">None (250 OK)</span>
                        )}
                      </td>
                      <td className="py-3.5 px-5 text-xs text-amber-400/90 font-mono">
                        {l.next_retry_at ? new Date(l.next_retry_at).toLocaleTimeString() : '—'}
                      </td>
                      <td className="py-3.5 px-5 text-xs text-slate-400 font-mono text-right">
                        {new Date(l.created_at).toLocaleTimeString()}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
