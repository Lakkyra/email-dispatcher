'use client';

import { useState, useEffect } from 'react';
import { 
  FileCode2, 
  Plus, 
  Save, 
  Trash2, 
  CheckCircle2, 
  AlertTriangle, 
  Eye, 
  Sparkles,
  Copy
} from 'lucide-react';
import { 
  fetchTemplates, 
  createTemplate, 
  updateTemplate, 
  deleteTemplate, 
  previewTemplate, 
  Template 
} from '@/lib/api';

export default function TemplatesPage() {
  const [templates, setTemplates] = useState<Template[]>([]);
  const [selectedId, setSelectedId] = useState<string>('');
  
  // Editor form state
  const [name, setName] = useState('');
  const [subjectTemplate, setSubjectTemplate] = useState('');
  const [bodyHTML, setBodyHTML] = useState('');
  const [bodyText, setBodyText] = useState('');
  const [activeTab, setActiveTab] = useState<'html' | 'text'>('html');

  // Preview state
  const [previewSubject, setPreviewSubject] = useState('');
  const [previewHTML, setPreviewHTML] = useState('');
  const [previewText, setPreviewText] = useState('');
  const [previewError, setPreviewError] = useState('');
  const [saving, setSaving] = useState(false);

  const load = async () => {
    try {
      const res = await fetchTemplates();
      setTemplates(res.templates || []);
      if (!selectedId && res.templates?.length > 0) {
        selectTemplate(res.templates[0]);
      }
    } catch (err) {
      console.error(err);
    }
  };

  useEffect(() => {
    load();
  }, []);

  const selectTemplate = (t: Template) => {
    setSelectedId(t.id);
    setName(t.name);
    setSubjectTemplate(t.subject_template);
    setBodyHTML(t.body_html);
    setBodyText(t.body_text);
  };

  const handleNewTemplate = () => {
    setSelectedId('');
    setName('New Announcement Template');
    setSubjectTemplate('Welcome, {{.FirstName}}!');
    setBodyHTML('<h2>Hello {{.FirstName}},</h2>\n<p>We are thrilled to welcome you to our community!</p>\n<p>Best regards,<br>The Team</p>');
    setBodyText('Hello {{.FirstName}},\n\nWe are thrilled to welcome you to our community!\n\nBest regards,\nThe Team');
  };

  // Live preview update with debounce
  useEffect(() => {
    const timer = setTimeout(async () => {
      if (!subjectTemplate && !bodyHTML && !bodyText) return;
      try {
        const res = await previewTemplate({
          subject_template: subjectTemplate,
          body_html: bodyHTML,
          body_text: bodyText,
          first_name: 'Alex',
          last_name: 'Taylor',
          email: 'alex.taylor@example.com',
        });
        setPreviewSubject(res.subject);
        setPreviewHTML(res.body_html);
        setPreviewText(res.body_text);
        setPreviewError('');
      } catch (err: any) {
        setPreviewError(err.message || 'Syntax error');
      }
    }, 250);

    return () => clearTimeout(timer);
  }, [subjectTemplate, bodyHTML, bodyText]);

  const handleSave = async () => {
    if (!name || !subjectTemplate) {
      alert('Template name and subject are required');
      return;
    }
    setSaving(true);
    try {
      if (selectedId) {
        await updateTemplate(selectedId, {
          name,
          subject_template: subjectTemplate,
          body_html: bodyHTML,
          body_text: bodyText,
        });
      } else {
        const created = await createTemplate({
          name,
          subject_template: subjectTemplate,
          body_html: bodyHTML,
          body_text: bodyText,
        });
        setSelectedId(created.id);
      }
      load();
    } catch (err: any) {
      alert(err.message || 'Failed saving template');
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async () => {
    if (!selectedId) return;
    if (!confirm('Are you sure you want to delete this template?')) return;
    try {
      await deleteTemplate(selectedId);
      setSelectedId('');
      load();
    } catch (err: any) {
      alert(err.message || 'Failed deleting template');
    }
  };

  const insertVariable = (variable: string) => {
    if (activeTab === 'html') {
      setBodyHTML((prev) => prev + variable);
    } else {
      setBodyText((prev) => prev + variable);
    }
  };

  return (
    <div className="p-8 max-w-7xl mx-auto space-y-6 w-full flex flex-col h-[calc(100vh-2rem)]">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 flex-shrink-0">
        <div>
          <h1 className="text-2xl font-bold text-white flex items-center gap-2">
            <FileCode2 className="w-6 h-6 text-brand-400" />
            Template Studio
          </h1>
          <p className="text-sm text-slate-400 mt-1">
            Dynamic RFC 2046 MIME composition with live split-screen preview and pre-save verification.
          </p>
        </div>

        <div className="flex items-center gap-3">
          <button
            onClick={handleNewTemplate}
            className="flex items-center gap-2 px-4 py-2 rounded-xl bg-surface-100 hover:bg-surface-50 border border-white/[0.08] text-sm font-semibold text-slate-200 hover:text-white transition-all"
          >
            <Plus className="w-4 h-4" />
            New
          </button>
          {selectedId && (
            <button
              onClick={handleDelete}
              className="p-2.5 rounded-xl bg-rose-500/10 hover:bg-rose-500/20 text-rose-400 border border-rose-500/20 transition-all"
              title="Delete Template"
            >
              <Trash2 className="w-4 h-4" />
            </button>
          )}
          <button
            onClick={handleSave}
            disabled={saving}
            className="flex items-center gap-2 px-5 py-2.5 rounded-xl bg-gradient-to-r from-brand-600 to-accent-purple hover:from-brand-500 text-sm font-semibold text-white shadow-glow-brand transition-all disabled:opacity-50"
          >
            <Save className="w-4 h-4" />
            {saving ? 'Saving...' : 'Save Template'}
          </button>
        </div>
      </div>

      {/* Split Screen Container */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6 flex-1 min-h-0">
        {/* Left: Visual Editor */}
        <div className="glass-panel rounded-2xl p-5 flex flex-col space-y-4 overflow-y-auto">
          {/* Template Select */}
          <div>
            <label className="block text-xs font-semibold text-slate-400 uppercase tracking-wider mb-1.5">
              Template Selection
            </label>
            <select
              value={selectedId}
              onChange={(e) => {
                const found = templates.find((t) => t.id === e.target.value);
                if (found) selectTemplate(found);
              }}
              className="glass-input w-full px-3.5 py-2 rounded-xl text-sm"
            >
              {templates.map((t) => (
                <option key={t.id} value={t.id}>{t.name}</option>
              ))}
            </select>
          </div>

          <div>
            <label className="block text-xs font-semibold text-slate-400 uppercase tracking-wider mb-1.5">
              Template Name
            </label>
            <input
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g. Welcome Series #1"
              className="glass-input w-full px-3.5 py-2 rounded-xl text-sm"
            />
          </div>

          <div>
            <label className="block text-xs font-semibold text-slate-400 uppercase tracking-wider mb-1.5">
              Subject Line Template
            </label>
            <input
              type="text"
              value={subjectTemplate}
              onChange={(e) => setSubjectTemplate(e.target.value)}
              placeholder="e.g. Exclusive Update for {{.FirstName}}"
              className="glass-input w-full px-3.5 py-2 rounded-xl text-sm font-mono text-brand-300"
            />
          </div>

          {/* Variable Injection Pills */}
          <div>
            <span className="text-[11px] font-semibold text-slate-400 uppercase tracking-wider block mb-1.5">
              Insert Variable Tokens
            </span>
            <div className="flex flex-wrap gap-1.5">
              {['{{.FirstName}}', '{{.LastName}}', '{{.FullName}}', '{{.Email}}', '{{.Attributes.company}}'].map((v) => (
                <button
                  key={v}
                  type="button"
                  onClick={() => insertVariable(v)}
                  className="px-2.5 py-1 rounded-lg bg-surface-100 hover:bg-brand-600/30 text-[11px] font-mono text-brand-300 border border-brand-500/20 transition-all hover:text-white"
                >
                  + {v}
                </button>
              ))}
            </div>
          </div>

          {/* Editor Tabs: HTML vs Text */}
          <div className="flex-1 flex flex-col min-h-[260px] space-y-2">
            <div className="flex items-center justify-between border-b border-white/[0.06] pb-2">
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => setActiveTab('html')}
                  className={`px-3 py-1 rounded-lg text-xs font-semibold transition-all ${
                    activeTab === 'html' ? 'bg-brand-600 text-white' : 'text-slate-400 hover:text-white'
                  }`}
                >
                  HTML Version
                </button>
                <button
                  type="button"
                  onClick={() => setActiveTab('text')}
                  className={`px-3 py-1 rounded-lg text-xs font-semibold transition-all ${
                    activeTab === 'text' ? 'bg-brand-600 text-white' : 'text-slate-400 hover:text-white'
                  }`}
                >
                  Plain-Text Fallback
                </button>
              </div>
            </div>

            {activeTab === 'html' ? (
              <textarea
                value={bodyHTML}
                onChange={(e) => setBodyHTML(e.target.value)}
                placeholder="<p>HTML markup with {{.FirstName}} tokens...</p>"
                className="glass-input flex-1 p-3.5 rounded-xl font-mono text-xs text-slate-200 resize-none leading-relaxed"
              />
            ) : (
              <textarea
                value={bodyText}
                onChange={(e) => setBodyText(e.target.value)}
                placeholder="Plain text fallback..."
                className="glass-input flex-1 p-3.5 rounded-xl font-mono text-xs text-slate-200 resize-none leading-relaxed"
              />
            )}
          </div>
        </div>

        {/* Right: Live Preview */}
        <div className="glass-panel rounded-2xl p-5 flex flex-col space-y-4 overflow-hidden">
          <div className="flex items-center justify-between border-b border-white/[0.06] pb-3">
            <div className="flex items-center gap-2">
              <Eye className="w-4 h-4 text-emerald-400" />
              <span className="text-sm font-bold text-white">Live Render Preview</span>
            </div>

            {previewError ? (
              <span className="text-xs text-rose-400 flex items-center gap-1 font-medium">
                <AlertTriangle className="w-3.5 h-3.5" /> Syntax Error
              </span>
            ) : (
              <span className="text-xs text-emerald-400 flex items-center gap-1 font-medium">
                <CheckCircle2 className="w-3.5 h-3.5" /> Valid Syntax
              </span>
            )}
          </div>

          {previewError && (
            <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/20 text-xs text-rose-300 font-mono">
              {previewError}
            </div>
          )}

          {/* Rendered Subject */}
          <div className="p-3 rounded-xl bg-surface-300/60 border border-white/[0.04]">
            <span className="text-[10px] text-slate-400 uppercase tracking-wider block">Rendered Subject</span>
            <p className="text-sm font-semibold text-white mt-0.5">{previewSubject || '—'}</p>
          </div>

          {/* Rendered Body Preview */}
          <div className="flex-1 bg-white rounded-xl p-6 overflow-y-auto text-slate-900 border border-slate-200">
            {previewHTML ? (
              <div 
                className="prose prose-sm max-w-none text-slate-900"
                dangerouslySetInnerHTML={{ __html: previewHTML }} 
              />
            ) : (
              <pre className="font-mono text-xs whitespace-pre-wrap text-slate-800">
                {previewText || 'No template content to preview'}
              </pre>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
