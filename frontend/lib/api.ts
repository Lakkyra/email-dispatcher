const API_BASE = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080/api';

export interface Stats {
  total_contacts: number;
  active_contacts: number;
  total_segments: number;
  total_templates: number;
  total_campaigns: number;
  running_campaigns: number;
  total_sent: number;
  total_failed: number;
  pending_retries: number;
  circuit_breaker: 'closed' | 'open' | 'half-open';
}

export interface Contact {
  id: string;
  email: string;
  first_name: string;
  last_name: string;
  status: 'active' | 'unsubscribed' | 'bounced';
  attributes: Record<string, any>;
  created_at: string;
}

export interface Segment {
  id: string;
  name: string;
  description: string;
  type: 'static' | 'dynamic';
  filter_rules?: any;
  created_at: string;
}

export interface Template {
  id: string;
  name: string;
  subject_template: string;
  body_html: string;
  body_text: string;
  variables: string[];
  created_at: string;
}

export interface Campaign {
  id: string;
  title: string;
  template_id: string;
  segment_id: string;
  status: 'draft' | 'scheduled' | 'running' | 'paused' | 'completed' | 'failed';
  scheduled_at?: string;
  started_at?: string;
  completed_at?: string;
  total_recipients: number;
  sent_count: number;
  failed_count: number;
  created_at: string;
}

export interface DispatchLog {
  id: string;
  campaign_id: string;
  contact_id: string;
  status: 'queued' | 'sending' | 'sent' | 'failed' | 'retrying';
  attempts: number;
  last_error: string;
  next_retry_at?: string;
  sent_at?: string;
  created_at: string;
}

export async function fetchStats(): Promise<Stats> {
  const res = await fetch(`${API_BASE}/stats`, { cache: 'no-store' });
  if (!res.ok) throw new Error('Failed fetching stats');
  return res.json();
}

export async function fetchContacts(limit = 50, offset = 0, status = '', search = ''): Promise<{ contacts: Contact[]; total: number }> {
  const params = new URLSearchParams({ limit: String(limit), offset: String(offset), status, search });
  const res = await fetch(`${API_BASE}/contacts?${params}`, { cache: 'no-store' });
  if (!res.ok) throw new Error('Failed fetching contacts');
  return res.json();
}

export async function createContact(data: Partial<Contact>): Promise<Contact> {
  const res = await fetch(`${API_BASE}/contacts`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  });
  if (!res.ok) {
    const err = await res.json();
    throw new Error(err.error || 'Failed creating contact');
  }
  return res.json();
}

export async function deleteContact(id: string): Promise<void> {
  const res = await fetch(`${API_BASE}/contacts?id=${id}`, { method: 'DELETE' });
  if (!res.ok) throw new Error('Failed deleting contact');
}

export async function uploadContactsCSV(file: File): Promise<{ total_rows: number; inserted: number; updated: number; skipped: number; errors?: string[] }> {
  const formData = new FormData();
  formData.append('file', file);
  const res = await fetch(`${API_BASE}/contacts/import-csv`, {
    method: 'POST',
    body: formData,
  });
  if (!res.ok) {
    const err = await res.json();
    throw new Error(err.error || 'Failed uploading CSV');
  }
  return res.json();
}

export async function fetchSegments(): Promise<{ segments: Segment[]; total: number }> {
  const res = await fetch(`${API_BASE}/segments`, { cache: 'no-store' });
  if (!res.ok) throw new Error('Failed fetching segments');
  return res.json();
}

export async function createSegment(data: Partial<Segment>): Promise<Segment> {
  const res = await fetch(`${API_BASE}/segments`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  });
  if (!res.ok) {
    const err = await res.json();
    throw new Error(err.error || 'Failed creating segment');
  }
  return res.json();
}

export async function fetchSegmentMembers(id: string): Promise<{ members: Contact[]; total: number }> {
  const res = await fetch(`${API_BASE}/segments/members?id=${id}`, { cache: 'no-store' });
  if (!res.ok) throw new Error('Failed fetching segment members');
  return res.json();
}

export async function deleteSegment(id: string): Promise<void> {
  const res = await fetch(`${API_BASE}/segments?id=${id}`, { method: 'DELETE' });
  if (!res.ok) throw new Error('Failed deleting segment');
}

export async function fetchTemplates(): Promise<{ templates: Template[]; total: number }> {
  const res = await fetch(`${API_BASE}/templates`, { cache: 'no-store' });
  if (!res.ok) throw new Error('Failed fetching templates');
  return res.json();
}

export async function createTemplate(data: Partial<Template>): Promise<Template> {
  const res = await fetch(`${API_BASE}/templates`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  });
  if (!res.ok) {
    const err = await res.json();
    throw new Error(err.error || 'Failed creating template');
  }
  return res.json();
}

export async function updateTemplate(id: string, data: Partial<Template>): Promise<Template> {
  const res = await fetch(`${API_BASE}/templates?id=${id}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  });
  if (!res.ok) {
    const err = await res.json();
    throw new Error(err.error || 'Failed updating template');
  }
  return res.json();
}

export async function deleteTemplate(id: string): Promise<void> {
  const res = await fetch(`${API_BASE}/templates?id=${id}`, { method: 'DELETE' });
  if (!res.ok) throw new Error('Failed deleting template');
}

export async function previewTemplate(data: {
  subject_template: string;
  body_html: string;
  body_text: string;
  first_name?: string;
  last_name?: string;
  email?: string;
}): Promise<{ subject: string; body_html: string; body_text: string }> {
  const res = await fetch(`${API_BASE}/templates/preview`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  });
  if (!res.ok) {
    const err = await res.json();
    throw new Error(err.error || 'Failed previewing template');
  }
  return res.json();
}

export async function fetchCampaigns(status = ''): Promise<{ campaigns: Campaign[]; total: number }> {
  const params = new URLSearchParams({ status });
  const res = await fetch(`${API_BASE}/campaigns?${params}`, { cache: 'no-store' });
  if (!res.ok) throw new Error('Failed fetching campaigns');
  return res.json();
}

export async function createCampaign(data: { title: string; template_id: string; segment_id: string; scheduled_at?: string }): Promise<Campaign> {
  const res = await fetch(`${API_BASE}/campaigns`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  });
  if (!res.ok) {
    const err = await res.json();
    throw new Error(err.error || 'Failed creating campaign');
  }
  return res.json();
}

export async function launchCampaign(id: string): Promise<{ status: string; message: string }> {
  const res = await fetch(`${API_BASE}/campaigns/launch?id=${id}`, { method: 'POST' });
  if (!res.ok) throw new Error('Failed launching campaign');
  return res.json();
}

export async function pauseCampaign(id: string): Promise<{ status: string; message: string }> {
  const res = await fetch(`${API_BASE}/campaigns/pause?id=${id}`, { method: 'POST' });
  if (!res.ok) throw new Error('Failed pausing campaign');
  return res.json();
}

export async function deleteCampaign(id: string): Promise<void> {
  const res = await fetch(`${API_BASE}/campaigns?id=${id}`, { method: 'DELETE' });
  if (!res.ok) throw new Error('Failed deleting campaign');
}

export async function fetchLogs(limit = 100, offset = 0, campaign_id = '', status = ''): Promise<{ logs: DispatchLog[]; total: number }> {
  const params = new URLSearchParams({ limit: String(limit), offset: String(offset), campaign_id, status });
  const res = await fetch(`${API_BASE}/logs?${params}`, { cache: 'no-store' });
  if (!res.ok) throw new Error('Failed fetching logs');
  return res.json();
}
