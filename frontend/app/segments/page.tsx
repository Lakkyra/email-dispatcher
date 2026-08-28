'use client';

import { useState, useEffect } from 'react';
import { 
  Layers, 
  Plus, 
  Trash2, 
  Eye, 
  Users, 
  Sparkles, 
  Filter, 
  CheckCircle2 
} from 'lucide-react';
import { 
  fetchSegments, 
  createSegment, 
  deleteSegment, 
  fetchSegmentMembers, 
  Segment, 
  Contact 
} from '@/lib/api';

export default function SegmentsPage() {
  const [segments, setSegments] = useState<Segment[]>([]);
  const [loading, setLoading] = useState(true);

  // Create Modal
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [field, setField] = useState('status');
  const [operator, setOperator] = useState('equals');
  const [value, setValue] = useState('active');
  const [submitting, setSubmitting] = useState(false);

  // Preview Drawer/Modal
  const [previewSegment, setPreviewSegment] = useState<Segment | null>(null);
  const [previewMembers, setPreviewMembers] = useState<Contact[]>([]);
  const [previewTotal, setPreviewTotal] = useState(0);
  const [loadingPreview, setLoadingPreview] = useState(false);

  const load = async () => {
    try {
      setLoading(true);
      const res = await fetchSegments();
      setSegments(res.segments || []);
    } catch (err) {
      console.error(err);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, []);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name) return;
    setSubmitting(true);
    try {
      const rule = {
        field,
        operator,
        value,
      };
      await createSegment({
        name,
        description,
        type: 'dynamic',
        filter_rules: [rule],
      });
      setShowCreateModal(false);
      setName('');
      setDescription('');
      load();
    } catch (err: any) {
      alert(err.message || 'Failed creating segment');
    } finally {
      setSubmitting(false);
    }
  };

  const handleDelete = async (id: string) => {
    if (!confirm('Are you sure you want to delete this segment?')) return;
    try {
      await deleteSegment(id);
      load();
    } catch (err: any) {
      alert(err.message || 'Failed deleting segment');
    }
  };

  const handlePreview = async (s: Segment) => {
    setPreviewSegment(s);
    setLoadingPreview(true);
    try {
      const res = await fetchSegmentMembers(s.id);
      setPreviewMembers(res.members || []);
      setPreviewTotal(res.total || 0);
    } catch (err) {
      console.error(err);
    } finally {
      setLoadingPreview(false);
    }
  };

  return (
    <div className="p-8 max-w-7xl mx-auto space-y-8 w-full">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-white flex items-center gap-2">
            <Layers className="w-6 h-6 text-brand-400" />
            Audience Segments
          </h1>
          <p className="text-sm text-slate-400 mt-1">
            Dynamic rule criteria, static membership groups, and instant size preview.
          </p>
        </div>

        <button
          onClick={() => setShowCreateModal(true)}
          className="flex items-center gap-2 px-4 py-2.5 rounded-xl bg-gradient-to-r from-brand-600 to-accent-purple hover:from-brand-500 text-sm font-semibold text-white shadow-glow-brand transition-all"
        >
          <Plus className="w-4 h-4" />
          Create Segment
        </button>
      </div>

      {/* Segments Grid */}
      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-6">
        {segments.map((s) => (
          <div key={s.id} className="glass-card rounded-2xl p-6 flex flex-col justify-between space-y-4">
            <div>
              <div className="flex items-start justify-between gap-2">
                <div>
                  <h3 className="font-bold text-white text-lg">{s.name}</h3>
                  <span className="text-[11px] font-semibold px-2 py-0.5 rounded-full bg-brand-500/10 text-brand-400 border border-brand-500/20 uppercase tracking-wider mt-1 inline-block">
                    {s.type} rule
                  </span>
                </div>
                <button
                  onClick={() => handleDelete(s.id)}
                  className="p-1.5 rounded-lg text-slate-500 hover:text-rose-400 hover:bg-rose-500/10 transition-all"
                  title="Delete Segment"
                >
                  <Trash2 className="w-4 h-4" />
                </button>
              </div>

              <p className="text-xs text-slate-400 mt-3 line-clamp-2">
                {s.description || 'Target group for automated delivery.'}
              </p>

              {s.filter_rules && (
                <div className="mt-4 p-3 rounded-xl bg-surface-300/40 border border-white/[0.04] text-xs font-mono text-slate-300">
                  <div className="flex items-center gap-1 text-[10px] text-slate-500 uppercase tracking-wider mb-1">
                    <Filter className="w-3 h-3 text-brand-400" /> Filter Criteria
                  </div>
                  {Array.isArray(s.filter_rules) ? (
                    s.filter_rules.map((r: any, idx: number) => (
                      <span key={idx} className="block text-brand-300">
                        {r.field} {r.operator} &quot;{r.value}&quot;
                      </span>
                    ))
                  ) : (
                    <span className="text-slate-500">Custom rules</span>
                  )}
                </div>
              )}
            </div>

            <div className="pt-3 border-t border-white/[0.05] flex items-center justify-between">
              <span className="text-xs text-slate-500 font-mono">
                {new Date(s.created_at).toLocaleDateString()}
              </span>

              <button
                onClick={() => handlePreview(s)}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-surface-100/70 hover:bg-surface-50 text-slate-200 hover:text-white text-xs font-medium border border-white/[0.08] transition-all"
              >
                <Eye className="w-3.5 h-3.5 text-brand-400" />
                Preview Audience
              </button>
            </div>
          </div>
        ))}
      </div>

      {/* Create Segment Modal */}
      {showCreateModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/70 backdrop-blur-sm">
          <div className="glass-panel w-full max-w-lg rounded-2xl p-6 border border-white/10 shadow-glass space-y-5">
            <h2 className="text-xl font-bold text-white flex items-center gap-2">
              <Sparkles className="w-5 h-5 text-accent-purple" />
              Dynamic Segment Builder
            </h2>

            <form onSubmit={handleCreate} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold text-slate-300 uppercase tracking-wider mb-1.5">
                  Segment Name *
                </label>
                <input
                  type="text"
                  required
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="e.g. Active VIP Customers"
                  className="glass-input w-full px-3.5 py-2.5 rounded-xl text-sm"
                />
              </div>

              <div>
                <label className="block text-xs font-semibold text-slate-300 uppercase tracking-wider mb-1.5">
                  Description
                </label>
                <input
                  type="text"
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  placeholder="e.g. Filter for active engaged users"
                  className="glass-input w-full px-3.5 py-2.5 rounded-xl text-sm"
                />
              </div>

              {/* Visual Rule Builder */}
              <div className="p-4 rounded-xl bg-surface-300/40 border border-white/[0.06] space-y-3">
                <span className="text-xs font-semibold text-slate-300 uppercase tracking-wider block">
                  Rule Condition: WHERE
                </span>
                <div className="grid grid-cols-3 gap-2">
                  <select
                    value={field}
                    onChange={(e) => setField(e.target.value)}
                    className="glass-input px-2.5 py-2 rounded-lg text-xs"
                  >
                    <option value="status">status</option>
                    <option value="email">email</option>
                    <option value="first_name">first_name</option>
                    <option value="last_name">last_name</option>
                    <option value="tier">attribute: tier</option>
                  </select>

                  <select
                    value={operator}
                    onChange={(e) => setOperator(e.target.value)}
                    className="glass-input px-2.5 py-2 rounded-lg text-xs"
                  >
                    <option value="equals">equals</option>
                    <option value="not_equals">not equals</option>
                    <option value="contains">contains</option>
                    <option value="starts_with">starts with</option>
                    <option value="ends_with">ends with</option>
                  </select>

                  <input
                    type="text"
                    required
                    value={value}
                    onChange={(e) => setValue(e.target.value)}
                    placeholder="value"
                    className="glass-input px-2.5 py-2 rounded-lg text-xs"
                  />
                </div>
              </div>

              <div className="flex items-center justify-end gap-3 pt-4 border-t border-white/[0.08]">
                <button
                  type="button"
                  onClick={() => setShowCreateModal(false)}
                  className="px-4 py-2 rounded-xl text-sm font-medium text-slate-400 hover:text-white"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={submitting}
                  className="px-5 py-2.5 rounded-xl bg-brand-600 hover:bg-brand-500 text-white font-semibold text-sm shadow-glow-brand transition-all disabled:opacity-50"
                >
                  {submitting ? 'Creating...' : 'Create Segment'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Preview Audience Modal */}
      {previewSegment && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/70 backdrop-blur-sm">
          <div className="glass-panel w-full max-w-2xl rounded-2xl p-6 border border-white/10 shadow-glass space-y-4 max-h-[85vh] flex flex-col">
            <div className="flex items-center justify-between border-b border-white/[0.08] pb-3">
              <div>
                <h2 className="text-lg font-bold text-white flex items-center gap-2">
                  <Users className="w-5 h-5 text-brand-400" />
                  Audience Preview: {previewSegment.name}
                </h2>
                <p className="text-xs text-slate-400 mt-0.5">
                  Calculated matching members: <span className="font-mono text-emerald-400 font-bold">{previewTotal}</span>
                </p>
              </div>
              <button
                onClick={() => setPreviewSegment(null)}
                className="text-slate-400 hover:text-white text-sm"
              >
                ✕
              </button>
            </div>

            <div className="flex-1 overflow-y-auto space-y-2 pr-1">
              {loadingPreview ? (
                <p className="text-xs text-slate-400 py-8 text-center">Calculating matching contacts...</p>
              ) : previewMembers.length === 0 ? (
                <p className="text-xs text-slate-400 py-8 text-center">No contacts match this segment rule currently.</p>
              ) : (
                previewMembers.map((m) => (
                  <div key={m.id} className="p-3 rounded-xl bg-surface-300/40 border border-white/[0.04] text-xs flex items-center justify-between">
                    <div>
                      <span className="font-semibold text-white">{m.first_name || m.last_name ? `${m.first_name} ${m.last_name}` : '—'}</span>
                      <p className="font-mono text-slate-400">{m.email}</p>
                    </div>
                    <span className="px-2 py-0.5 rounded-full text-[10px] font-semibold uppercase bg-emerald-500/10 text-emerald-400 border border-emerald-500/20">
                      {m.status}
                    </span>
                  </div>
                ))
              )}
            </div>

            <div className="pt-3 border-t border-white/[0.08] flex justify-end">
              <button
                onClick={() => setPreviewSegment(null)}
                className="px-4 py-2 rounded-xl text-sm font-medium bg-surface-100 hover:bg-surface-50 text-white"
              >
                Close Preview
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
