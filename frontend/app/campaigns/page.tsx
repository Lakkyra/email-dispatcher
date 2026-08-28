'use client';

import { useState, useEffect } from 'react';
import { 
  Send, 
  Play, 
  Pause, 
  Trash2, 
  Plus, 
  Calendar, 
  Layers, 
  FileCode2, 
  RefreshCw,
  AlertCircle
} from 'lucide-react';
import { 
  fetchCampaigns, 
  createCampaign, 
  launchCampaign, 
  pauseCampaign, 
  deleteCampaign,
  fetchSegments, 
  fetchTemplates,
  Campaign, 
  Segment, 
  Template 
} from '@/lib/api';

export default function CampaignsPage() {
  const [campaigns, setCampaigns] = useState<Campaign[]>([]);
  const [segments, setSegments] = useState<Segment[]>([]);
  const [templates, setTemplates] = useState<Template[]>([]);
  const [loading, setLoading] = useState(true);
  const [statusFilter, setStatusFilter] = useState('');
  
  // Modal state
  const [showModal, setShowModal] = useState(false);
  const [title, setTitle] = useState('');
  const [segmentId, setSegmentId] = useState('');
  const [templateId, setTemplateId] = useState('');
  const [scheduledAt, setScheduledAt] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const load = async () => {
    try {
      const [c, s, t] = await Promise.all([
        fetchCampaigns(statusFilter),
        fetchSegments(),
        fetchTemplates(),
      ]);
      setCampaigns(c.campaigns || []);
      setSegments(s.segments || []);
      setTemplates(t.templates || []);
      if (!segmentId && s.segments?.length > 0) setSegmentId(s.segments[0].id);
      if (!templateId && t.templates?.length > 0) setTemplateId(t.templates[0].id);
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
  }, [statusFilter]);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!title || !segmentId || !templateId) return;

    setSubmitting(true);
    try {
      await createCampaign({
        title,
        segment_id: segmentId,
        template_id: templateId,
        scheduled_at: scheduledAt ? new Date(scheduledAt).toISOString() : undefined,
      });
      setShowModal(false);
      setTitle('');
      setScheduledAt('');
      load();
    } catch (err: any) {
      alert(err.message || 'Failed creating campaign');
    } finally {
      setSubmitting(false);
    }
  };

  const handleLaunch = async (id: string) => {
    try {
      await launchCampaign(id);
      load();
    } catch (err: any) {
      alert(err.message || 'Failed to launch');
    }
  };

  const handlePause = async (id: string) => {
    try {
      await pauseCampaign(id);
      load();
    } catch (err: any) {
      alert(err.message || 'Failed to pause');
    }
  };

  const handleDelete = async (id: string) => {
    if (!confirm('Are you sure you want to delete this campaign?')) return;
    try {
      await deleteCampaign(id);
      load();
    } catch (err: any) {
      alert(err.message || 'Failed to delete');
    }
  };

  return (
    <div className="p-8 max-w-7xl mx-auto space-y-8 w-full">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-white flex items-center gap-2">
            <Send className="w-6 h-6 text-brand-400" />
            Campaign Orchestration
          </h1>
          <p className="text-sm text-slate-400 mt-1">
            Manage lifecycle states, configure future deliveries, and track progress.
          </p>
        </div>

        <div className="flex items-center gap-3">
          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            className="glass-input px-3 py-2 rounded-xl text-sm font-medium"
          >
            <option value="">All Statuses</option>
            <option value="draft">Draft</option>
            <option value="scheduled">Scheduled</option>
            <option value="running">Running</option>
            <option value="paused">Paused</option>
            <option value="completed">Completed</option>
            <option value="failed">Failed</option>
          </select>

          <button
            onClick={() => setShowModal(true)}
            className="flex items-center gap-2 px-4 py-2.5 rounded-xl bg-gradient-to-r from-brand-600 to-accent-purple hover:from-brand-500 hover:to-accent-purple/90 text-sm font-semibold text-white shadow-glow-brand transition-all"
          >
            <Plus className="w-4 h-4" />
            Create Campaign
          </button>
        </div>
      </div>

      {/* Campaign Cards Grid */}
      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-6">
        {campaigns.map((c) => {
          const progress = c.total_recipients > 0
            ? Math.min(100, Math.round(((c.sent_count + c.failed_count) / c.total_recipients) * 100))
            : (c.status === 'completed' ? 100 : 0);

          const statusBadge = {
            draft: 'bg-slate-500/10 text-slate-300 border-slate-500/20',
            scheduled: 'bg-amber-500/10 text-amber-300 border-amber-500/20',
            running: 'bg-brand-500/10 text-brand-300 border-brand-500/20 animate-pulse',
            paused: 'bg-rose-500/10 text-rose-300 border-rose-500/20',
            completed: 'bg-emerald-500/10 text-emerald-300 border-emerald-500/20',
            failed: 'bg-red-500/10 text-red-400 border-red-500/20',
          }[c.status] || 'bg-slate-500/10 text-slate-300';

          return (
            <div key={c.id} className="glass-card rounded-2xl p-6 flex flex-col justify-between space-y-4">
              <div>
                <div className="flex items-start justify-between gap-2">
                  <h3 className="font-bold text-white text-lg line-clamp-1">{c.title}</h3>
                  <span className={`px-2.5 py-0.5 rounded-full text-[11px] font-semibold uppercase tracking-wider border ${statusBadge}`}>
                    {c.status}
                  </span>
                </div>

                {c.scheduled_at && (
                  <p className="text-xs text-amber-400/90 flex items-center gap-1.5 mt-2">
                    <Calendar className="w-3.5 h-3.5" />
                    Scheduled: {new Date(c.scheduled_at).toLocaleString()}
                  </p>
                )}

                <div className="mt-4 space-y-1.5">
                  <div className="flex justify-between text-xs text-slate-400">
                    <span>Progress</span>
                    <span className="font-mono text-slate-200">{progress}%</span>
                  </div>
                  <div className="w-full bg-slate-900 rounded-full h-2 overflow-hidden border border-white/[0.04]">
                    <div
                      className="h-full bg-gradient-to-r from-brand-500 to-accent-purple rounded-full transition-all duration-300"
                      style={{ width: `${progress}%` }}
                    />
                  </div>
                </div>

                <div className="grid grid-cols-3 gap-2 mt-4 pt-4 border-t border-white/[0.05] text-center">
                  <div>
                    <span className="text-[10px] text-slate-500 uppercase tracking-wider">Total</span>
                    <p className="font-mono text-sm font-semibold text-white">{c.total_recipients}</p>
                  </div>
                  <div>
                    <span className="text-[10px] text-emerald-500/80 uppercase tracking-wider">Sent</span>
                    <p className="font-mono text-sm font-semibold text-emerald-400">{c.sent_count}</p>
                  </div>
                  <div>
                    <span className="text-[10px] text-rose-500/80 uppercase tracking-wider">Failed</span>
                    <p className="font-mono text-sm font-semibold text-rose-400">{c.failed_count}</p>
                  </div>
                </div>
              </div>

              {/* Action Buttons */}
              <div className="flex items-center justify-between pt-2">
                <div className="flex items-center gap-2">
                  {(c.status === 'draft' || c.status === 'paused' || c.status === 'scheduled') && (
                    <button
                      onClick={() => handleLaunch(c.id)}
                      className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-brand-600 hover:bg-brand-500 text-white text-xs font-semibold shadow-glow-brand transition-all"
                    >
                      <Play className="w-3 h-3 fill-current" />
                      Launch
                    </button>
                  )}

                  {c.status === 'running' && (
                    <button
                      onClick={() => handlePause(c.id)}
                      className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-rose-600 hover:bg-rose-500 text-white text-xs font-semibold shadow-glow-rose transition-all"
                    >
                      <Pause className="w-3 h-3 fill-current" />
                      Pause
                    </button>
                  )}
                </div>

                <button
                  onClick={() => handleDelete(c.id)}
                  className="p-1.5 rounded-lg text-slate-500 hover:text-rose-400 hover:bg-rose-500/10 transition-all"
                  title="Delete Campaign"
                >
                  <Trash2 className="w-4 h-4" />
                </button>
              </div>
            </div>
          );
        })}
      </div>

      {/* Create Campaign Modal */}
      {showModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/70 backdrop-blur-sm">
          <div className="glass-panel w-full max-w-lg rounded-2xl p-6 border border-white/10 shadow-glass space-y-6">
            <h2 className="text-xl font-bold text-white flex items-center gap-2">
              <Send className="w-5 h-5 text-brand-400" />
              Create Email Campaign
            </h2>

            <form onSubmit={handleCreate} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold text-slate-300 uppercase tracking-wider mb-1.5">
                  Campaign Title
                </label>
                <input
                  type="text"
                  required
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  placeholder="e.g. Q3 Product Release Newsletter"
                  className="glass-input w-full px-3.5 py-2.5 rounded-xl text-sm"
                />
              </div>

              <div>
                <label className="block text-xs font-semibold text-slate-300 uppercase tracking-wider mb-1.5 flex items-center gap-1.5">
                  <Layers className="w-3.5 h-3.5 text-brand-400" />
                  Target Audience Segment
                </label>
                <select
                  required
                  value={segmentId}
                  onChange={(e) => setSegmentId(e.target.value)}
                  className="glass-input w-full px-3.5 py-2.5 rounded-xl text-sm"
                >
                  {segments.map((s) => (
                    <option key={s.id} value={s.id}>{s.name} ({s.type})</option>
                  ))}
                </select>
              </div>

              <div>
                <label className="block text-xs font-semibold text-slate-300 uppercase tracking-wider mb-1.5 flex items-center gap-1.5">
                  <FileCode2 className="w-3.5 h-3.5 text-accent-purple" />
                  Email Template
                </label>
                <select
                  required
                  value={templateId}
                  onChange={(e) => setTemplateId(e.target.value)}
                  className="glass-input w-full px-3.5 py-2.5 rounded-xl text-sm"
                >
                  {templates.map((t) => (
                    <option key={t.id} value={t.id}>{t.name}</option>
                  ))}
                </select>
              </div>

              <div>
                <label className="block text-xs font-semibold text-slate-300 uppercase tracking-wider mb-1.5 flex items-center gap-1.5">
                  <Calendar className="w-3.5 h-3.5 text-amber-400" />
                  Schedule Future Delivery (Optional)
                </label>
                <input
                  type="datetime-local"
                  value={scheduledAt}
                  onChange={(e) => setScheduledAt(e.target.value)}
                  className="glass-input w-full px-3.5 py-2.5 rounded-xl text-sm"
                />
                <p className="text-[11px] text-slate-500 mt-1">Leave empty to keep as a manual draft.</p>
              </div>

              <div className="flex items-center justify-end gap-3 pt-4 border-t border-white/[0.08]">
                <button
                  type="button"
                  onClick={() => setShowModal(false)}
                  className="px-4 py-2 rounded-xl text-sm font-medium text-slate-400 hover:text-white"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={submitting}
                  className="px-5 py-2.5 rounded-xl bg-brand-600 hover:bg-brand-500 text-white font-semibold text-sm shadow-glow-brand transition-all disabled:opacity-50"
                >
                  {submitting ? 'Creating...' : 'Create Campaign'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
