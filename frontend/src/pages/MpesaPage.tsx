import React, { useState, useEffect, useRef } from 'react';
import {
  ClipboardPaste,
  FileText,
  Plus,
  Share2,
  Smartphone,
  Upload,
  X,
} from 'lucide-react';
import { API_BASE } from '../api';

interface MpesaPageProps {
  selectedCurrency?: 'KES' | 'USD' | 'EUR' | 'GBP';
}

interface MpesaImport {
  id: number;
  created_at: string;
  transaction_ref: string;
  transaction_type: string;
  amount: number;
  fee: number;
  balance: number;
  sender: string;
  recipient: string;
  phone_number: string;
  transaction_date: string;
  status: string;
  error_message: string;
  expense_id: number | null;
  currency: string;
  fingerprint: string;
}

interface MpesaStats {
  imported: number;
  skipped: number;
  duplicates: number;
  failed: number;
}

interface PreviewItem {
  transaction_ref: string;
  transaction_type: string;
  amount: number;
  balance: number;
  sender: string;
  recipient: string;
  phone_number: string;
  transaction_date: string;
  currency: string;
}

interface ImportResult {
  imported: number;
  skipped: number;
  duplicates: number;
  failed: number;
  details?: Array<{
    transaction_ref: string;
    status: string;
    error_message: string;
    expense_id: number | null;
    amount: number;
    transaction_type: string;
  }>;
}

const formatCurrency = (value: number, currency = 'KES') =>
  new Intl.NumberFormat('en-KE', {
    style: 'currency',
    currency,
    maximumFractionDigits: 2,
  }).format(value);

const formatDate = (dateStr: string) => {
  const date = new Date(dateStr);
  if (Number.isNaN(date.getTime())) return dateStr;
  return new Intl.DateTimeFormat('en-KE', {
    timeZone: 'Africa/Nairobi',
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date);
};

const getStatusColor = (status: string) => {
  switch (status) {
    case 'imported':
      return 'bg-[#3B82F6] text-white';
    case 'skipped':
      return 'bg-amber-500 text-white';
    case 'duplicate':
      return 'bg-blue-500 text-white';
    case 'failed':
      return 'bg-red-500 text-white';
    default:
      return 'bg-gray-500 text-white';
  }
};

const getTypeColor = (type: string) => {
  switch (type) {
    case 'sent':
    case 'withdrawal':
      return 'bg-red-500/20 text-red-400 border border-red-500/30';
    case 'paybill':
    case 'buy_goods':
      return 'bg-purple-500/20 text-purple-400 border border-purple-500/30';
    case 'airtime':
      return 'bg-orange-500/20 text-orange-400 border border-orange-500/30';
    case 'reversal':
      return 'bg-gray-500/20 text-gray-400 border border-gray-500/30';
    case 'received':
    case 'deposit':
      return 'bg-[#3B82F6]/20 text-[#3B82F6] border border-[#3B82F6]/30';
    default:
      return 'bg-gray-500/20 text-gray-400 border border-gray-500/30';
  }
};

export const MpesaPage: React.FC<MpesaPageProps> = ({ selectedCurrency = 'KES' }) => {
  const [stats, setStats] = useState<MpesaStats>({ imported: 0, skipped: 0, duplicates: 0, failed: 0 });
  const [imports, setImports] = useState<MpesaImport[]>([]);
  const [loading, setLoading] = useState(true);

  const [showImportModal, setShowImportModal] = useState(false);
  const [activeImportTab, setActiveImportTab] = useState<'sms' | 'statement'>('sms');

  const [smsInput, setSmsInput] = useState('');
  const [importing, setImporting] = useState(false);

  const [selectedFile, setSelectedFile] = useState<File | null>(null);
  const [previewingStatement, setPreviewingStatement] = useState(false);
  const [statementPreview, setStatementPreview] = useState<PreviewItem[] | null>(null);
  const [isDragging, setIsDragging] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const [importResult, setImportResult] = useState<ImportResult | null>(null);

  const fetchStats = async () => {
    try {
      const res = await fetch(`${API_BASE}/api/integrations/mpesa/status`, {
        credentials: 'include',
      });
      if (res.ok) {
        const data = await res.json();
        setStats(data.stats || { imported: 0, skipped: 0, duplicates: 0, failed: 0 });
      }
    } catch (err) {
      console.error('Failed to fetch stats:', err);
    }
  };

  const fetchImports = async () => {
    try {
      const res = await fetch(`${API_BASE}/api/integrations/mpesa/imports?limit=50`, {
        credentials: 'include',
      });
      if (res.ok) {
        const data = await res.json();
        setImports(data || []);
      }
    } catch (err) {
      console.error('Failed to fetch imports:', err);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchStats();
    fetchImports();

    // Check for incoming PWA Web Share Target query parameters
    const urlParams = new URLSearchParams(window.location.search);
    const sharedText = urlParams.get('text') || urlParams.get('share_text') || urlParams.get('body');
    if (sharedText) {
      setSmsInput(sharedText);
      setActiveImportTab('sms');
      setShowImportModal(true);
      window.history.replaceState({}, document.title, window.location.pathname);
    }
  }, []);

  const handlePasteClipboard = async () => {
    try {
      const text = await navigator.clipboard.readText();
      if (!text.trim()) {
        alert('Clipboard is empty.');
        return;
      }
      setSmsInput(text.trim());
      setActiveImportTab('sms');
      setShowImportModal(true);
    } catch (err) {
      console.warn('Clipboard read error or not permitted', err);
      setActiveImportTab('sms');
      setShowImportModal(true);
    }
  };

  const handleImportSMS = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!smsInput.trim()) return;

    setImporting(true);
    setImportResult(null);

    try {
      const messages = smsInput.trim().split('\n').filter((m) => m.trim());
      const transactions = messages.map((msg) => ({ raw_message: msg.trim() }));

      const res = await fetch(`${API_BASE}/api/integrations/mpesa/import`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ transactions }),
      });

      if (res.ok) {
        const result = await res.json();
        setImportResult(result);
        setSmsInput('');
        fetchStats();
        fetchImports();
      } else {
        const errData = await res.json();
        setImportResult({
          imported: 0,
          skipped: 0,
          duplicates: 0,
          failed: 1,
          details: [
            {
              transaction_ref: '',
              status: 'failed',
              error_message: errData.error || 'Import failed',
              expense_id: null,
              amount: 0,
              transaction_type: '',
            },
          ],
        });
      }
    } catch (err) {
      console.error('Import failed:', err);
      setImportResult({
        imported: 0,
        skipped: 0,
        duplicates: 0,
        failed: 1,
        details: [
          {
            transaction_ref: '',
            status: 'failed',
            error_message: 'Server error',
            expense_id: null,
            amount: 0,
            transaction_type: '',
          },
        ],
      });
    } finally {
      setImporting(false);
    }
  };

  const selectStatementFile = (file: File) => {
    setSelectedFile(file);
    setStatementPreview(null);
    setImportResult(null);
  };

  const handleFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    if (e.target.files && e.target.files[0]) {
      selectStatementFile(e.target.files[0]);
    }
  };

  const handleFileDrop = (e: React.DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    setIsDragging(false);
    if (e.dataTransfer.files && e.dataTransfer.files[0]) {
      selectStatementFile(e.dataTransfer.files[0]);
    }
  };

  const handlePreviewStatement = async () => {
    if (!selectedFile) return;

    setPreviewingStatement(true);
    try {
      const formData = new FormData();
      formData.append('file', selectedFile);

      const res = await fetch(`${API_BASE}/api/integrations/mpesa/statement?preview=true`, {
        method: 'POST',
        credentials: 'include',
        body: formData,
      });

      if (res.ok) {
        const data = await res.json();
        if (data.preview && data.preview.transactions) {
          setStatementPreview(data.preview.transactions);
        } else {
          alert('No transactions could be detected in this file.');
        }
      } else {
        const err = await res.json();
        alert(err.error || 'Failed to parse statement.');
      }
    } catch (err) {
      console.error('Statement preview failed:', err);
      alert('Error connecting to server.');
    } finally {
      setPreviewingStatement(false);
    }
  };

  const handleCommitStatement = async () => {
    if (!selectedFile) return;

    setImporting(true);
    setImportResult(null);
    try {
      const formData = new FormData();
      formData.append('file', selectedFile);

      const res = await fetch(`${API_BASE}/api/integrations/mpesa/statement`, {
        method: 'POST',
        credentials: 'include',
        body: formData,
      });

      if (res.ok) {
        const data = await res.json();
        if (data.import) {
          setImportResult(data.import);
        }
        setSelectedFile(null);
        setStatementPreview(null);
        fetchStats();
        fetchImports();
      } else {
        const err = await res.json();
        alert(err.error || 'Failed to import statement.');
      }
    } catch (err) {
      console.error('Statement import failed:', err);
      alert('Server error while importing statement.');
    } finally {
      setImporting(false);
    }
  };

  const handleCreateExpense = async (importId: number) => {
    try {
      const res = await fetch(`${API_BASE}/api/integrations/mpesa/expense`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ import_id: importId }),
      });

      if (res.ok) {
        fetchImports();
        fetchStats();
      } else {
        const errData = await res.json();
        alert(errData.error || 'Failed to create expense');
      }
    } catch (err) {
      console.error('Failed to create expense:', err);
      alert('Server error');
    }
  };

  const handleDeleteImport = async (importId: number) => {
    if (!confirm('Delete this import record?')) return;

    try {
      const res = await fetch(`${API_BASE}/api/integrations/mpesa/import`, {
        method: 'DELETE',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ import_id: importId }),
      });

      if (res.ok) {
        fetchImports();
        fetchStats();
      }
    } catch (err) {
      console.error('Failed to delete import:', err);
    }
  };

  if (loading) {
    return (
      <div className="p-8 max-w-7xl mx-auto text-white font-sans">
        <p className="text-gray-400">Loading M-Pesa integration...</p>
      </div>
    );
  }

  return (
    <div className="p-8 max-w-7xl mx-auto text-white font-sans">
      <div className="flex flex-col md:flex-row justify-between items-start md:items-center gap-4 mb-8">
        <div>
          <span className="text-xs uppercase font-semibold tracking-wider text-gray-400">
            MULTI-CHANNEL INTEGRATIONS
          </span>
          <h1 className="text-4xl font-sans font-bold text-white mt-1">M-Pesa Sync & Statements</h1>
          <p className="text-sm text-gray-400 mt-1">
            Ingest transactions via SMS paste, Safaricom CSV/TSV statements, PWA sharing, or the mobile companion app.
          </p>
        </div>
        <div className="flex flex-wrap gap-2.5">
          <button
            onClick={handlePasteClipboard}
            className="inline-flex items-center gap-1.5 px-4 py-2.5 bg-[#14141A] border border-[rgba(255,255,255,0.1)] text-gray-300 font-medium rounded-full hover:bg-white/10 hover:text-white transition-colors cursor-pointer text-sm"
            title="Read M-Pesa SMS from Clipboard"
          >
            <ClipboardPaste size={15} aria-hidden />
            Paste Clipboard
          </button>
          <button
            onClick={() => {
              setActiveImportTab('statement');
              setShowImportModal(true);
            }}
            className="inline-flex items-center gap-1.5 px-4 py-2.5 bg-[#14141A] border border-[rgba(255,255,255,0.1)] text-gray-300 font-medium rounded-full hover:bg-white/10 hover:text-white transition-colors cursor-pointer text-sm"
          >
            <Upload size={15} aria-hidden />
            Upload Statement
          </button>
          <button
            onClick={() => {
              setActiveImportTab('sms');
              setShowImportModal(true);
            }}
            className="inline-flex items-center gap-1.5 px-5 py-2.5 bg-[#3B82F6] text-white font-semibold rounded-full hover:bg-[#2563EB] transition-colors cursor-pointer shadow-[0_0_24px_rgba(59,130,246,0.3)] text-sm"
          >
            <Plus size={16} strokeWidth={2.5} aria-hidden />
            Import SMS
          </button>
        </div>
      </div>

      {/* Integration Status Card */}
      <div className="bg-[#14141A] border border-[rgba(255,255,255,0.1)] rounded-2xl p-6 shadow-sm mb-8">
        <div className="flex items-center justify-between mb-6">
          <h2 className="text-xl font-bold text-white">Integration Status</h2>
          <span className="px-3 py-1 bg-[#3B82F6]/20 text-[#3B82F6] text-xs font-semibold rounded-full">
            Connected
          </span>
        </div>

        <div className="grid grid-cols-2 md:grid-cols-4 gap-4 mb-6">
          <div className="bg-[#14141A] border border-[rgba(255,255,255,0.1)] rounded-xl p-4">
            <div className="text-xs text-gray-400 mb-1">Imported</div>
            <div className="text-3xl font-sans font-bold text-[#3B82F6]">{stats.imported}</div>
          </div>
          <div className="bg-[#14141A] border border-[rgba(255,255,255,0.1)] rounded-xl p-4">
            <div className="text-xs text-gray-400 mb-1">Skipped</div>
            <div className="text-3xl font-sans font-bold text-amber-400">{stats.skipped}</div>
          </div>
          <div className="bg-[#14141A] border border-[rgba(255,255,255,0.1)] rounded-xl p-4">
            <div className="text-xs text-gray-400 mb-1">Duplicates</div>
            <div className="text-3xl font-sans font-bold text-blue-400">{stats.duplicates}</div>
          </div>
          <div className="bg-[#14141A] border border-[rgba(255,255,255,0.1)] rounded-xl p-4">
            <div className="text-xs text-gray-400 mb-1">Failed</div>
            <div className="text-3xl font-sans font-bold text-red-400">{stats.failed}</div>
          </div>
        </div>

        {/* Multi-Channel Ingestion Options */}
        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div className="bg-[#14141A] border border-[rgba(255,255,255,0.1)] rounded-xl p-4 flex flex-col justify-between">
            <div>
              <div className="flex items-center gap-2 text-[#3B82F6] font-semibold text-sm mb-1.5">
                <Smartphone size={16} aria-hidden />
                <span>Option 1: Mobile Companion</span>
              </div>
              <p className="text-xs text-gray-400 leading-relaxed">
                Connect your Android phone using the Spendly companion app. With your consent, it scans your M-Pesa SMS inbox and auto-syncs transactions.
              </p>
            </div>
            <span className="text-[11px] text-gray-500 font-mono mt-3">Android APK supported</span>
          </div>

          <div className="bg-[#14141A] border border-[rgba(255,255,255,0.1)] rounded-xl p-4 flex flex-col justify-between">
            <div>
              <div className="flex items-center gap-2 text-purple-400 font-semibold text-sm mb-1.5">
                <FileText size={16} aria-hidden />
                <span>Option 2: Statement Upload</span>
              </div>
              <p className="text-xs text-gray-400 leading-relaxed">
                Export your Safaricom M-Pesa statement as CSV, TSV, or text and upload it here to preview and bulk-import historical transactions.
              </p>
            </div>
            <button
              onClick={() => {
                setActiveImportTab('statement');
                setShowImportModal(true);
              }}
              className="text-xs text-purple-400 hover:text-purple-300 font-medium text-left mt-3 underline cursor-pointer"
            >
              Upload Statement File →
            </button>
          </div>

          <div className="bg-[#14141A] border border-[rgba(255,255,255,0.1)] rounded-xl p-4 flex flex-col justify-between">
            <div>
              <div className="flex items-center gap-2 text-blue-400 font-semibold text-sm mb-1.5">
                <Share2 size={16} aria-hidden />
                <span>Option 3: PWA Web Share</span>
              </div>
              <p className="text-xs text-gray-400 leading-relaxed">
                Install Spendly as a PWA on your phone, then share any M-Pesa SMS directly to Spendly or paste straight from your clipboard.
              </p>
            </div>
            <button
              onClick={handlePasteClipboard}
              className="text-xs text-blue-400 hover:text-blue-300 font-medium text-left mt-3 underline cursor-pointer"
            >
              Paste From Clipboard →
            </button>
          </div>
        </div>
      </div>

      {/* Recent Import Activity */}
      <div className="bg-[#14141A] border border-[rgba(255,255,255,0.1)] rounded-2xl overflow-hidden">
        <div className="p-6 border-b border-[rgba(255,255,255,0.1)] flex justify-between items-center">
          <div>
            <h2 className="text-xl font-bold text-white">Import History</h2>
            <p className="text-xs text-gray-400 mt-0.5">Showing last 50 processed transactions</p>
          </div>
          <span className="text-xs text-gray-400 bg-white/5 px-3 py-1 rounded-full border border-[rgba(255,255,255,0.1)]">
            {imports.length} Records
          </span>
        </div>

        {imports.length === 0 ? (
          <div className="p-12 text-center text-gray-400">
            <p className="text-lg mb-2">No imports yet</p>
            <p className="text-sm">Click "Import SMS" or "Upload Statement" to add your first M-Pesa transactions</p>
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-[#14141A] text-gray-400">
                <tr>
                  <th className="p-3 font-semibold">Date & Time</th>
                  <th className="p-3 font-semibold">Reference</th>
                  <th className="p-3 font-semibold">Type</th>
                  <th className="p-3 font-semibold">Amount</th>
                  <th className="p-3 font-semibold">Party</th>
                  <th className="p-3 font-semibold">Status</th>
                  <th className="p-3 font-semibold">Action</th>
                </tr>
              </thead>
              <tbody>
                {imports.map((imp) => (
                  <tr key={imp.id} className="border-t border-[rgba(255,255,255,0.1)] hover:bg-white/[0.02]">
                    <td className="p-3 text-gray-300">{formatDate(imp.transaction_date)}</td>
                    <td className="p-3 font-mono text-xs text-white">
                      {imp.transaction_ref || imp.fingerprint.slice(0, 12)}
                    </td>
                    <td className="p-3">
                      <span className={`px-2 py-1 rounded-full text-[10px] font-semibold ${getTypeColor(imp.transaction_type)}`}>
                        {imp.transaction_type.replace('_', ' ')}
                      </span>
                    </td>
                    <td className="p-3 font-semibold text-white">
                      {formatCurrency(imp.amount, imp.currency || selectedCurrency)}
                    </td>
                    <td className="p-3 text-gray-300">
                      {imp.sender || imp.recipient || imp.phone_number || '—'}
                    </td>
                    <td className="p-3">
                      <span className={`px-2 py-1 rounded-full text-[10px] font-semibold ${getStatusColor(imp.status)}`}>
                        {imp.status}
                      </span>
                    </td>
                    <td className="p-3">
                      <div className="flex items-center gap-2">
                        {imp.status === 'imported' && !imp.expense_id && (
                          <button
                            onClick={() => handleCreateExpense(imp.id)}
                            className="px-3 py-1 bg-[#3B82F6] text-white text-xs font-semibold rounded-lg hover:bg-[#2563EB] transition-colors cursor-pointer"
                          >
                            Create Expense
                          </button>
                        )}
                        {imp.expense_id && (
                          <span className="px-2 py-1 bg-gray-500 text-white text-xs font-semibold rounded-lg">
                            Expense #{imp.expense_id}
                          </span>
                        )}
                        {imp.status === 'failed' && (
                          <button
                            onClick={() => handleDeleteImport(imp.id)}
                            className="px-2 py-1 bg-red-500/20 text-red-400 text-xs font-semibold rounded-lg hover:bg-red-500/30 transition-colors cursor-pointer"
                          >
                            Delete
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* Import SMS / Statement Modal */}
      {showImportModal && (
        <div className="fixed inset-0 bg-black/70 backdrop-blur-sm flex items-center justify-center p-4 z-50">
          <div className="bg-[#14141A] border border-[rgba(255,255,255,0.1)] rounded-2xl p-6 w-full max-w-2xl text-white max-h-[90vh] flex flex-col overflow-hidden">
            <div className="flex justify-between items-center pb-4 border-b border-[rgba(255,255,255,0.1)]">
              <h3 className="text-xl font-bold">Import M-Pesa Data</h3>
              <button
                onClick={() => {
                  setShowImportModal(false);
                  setImportResult(null);
                  setStatementPreview(null);
                }}
                className="text-gray-400 hover:text-white cursor-pointer"
                aria-label="Close modal"
              >
                <X size={20} />
              </button>
            </div>

            {/* Segmented Tabs */}
            <div className="flex bg-[rgba(255,255,255,0.04)] p-1 rounded-xl my-4 border border-[rgba(255,255,255,0.1)]">
              <button
                type="button"
                onClick={() => setActiveImportTab('sms')}
                className={`flex-1 py-2 text-xs font-semibold rounded-lg transition-colors cursor-pointer ${
                  activeImportTab === 'sms'
                    ? 'bg-[#3B82F6] text-white shadow'
                    : 'text-gray-400 hover:text-white'
                }`}
              >
                SMS Messages (Paste / Share)
              </button>
              <button
                type="button"
                onClick={() => setActiveImportTab('statement')}
                className={`flex-1 py-2 text-xs font-semibold rounded-lg transition-colors cursor-pointer ${
                  activeImportTab === 'statement'
                    ? 'bg-[#3B82F6] text-white shadow'
                    : 'text-gray-400 hover:text-white'
                }`}
              >
                Statement Upload (CSV / TSV / TXT)
              </button>
            </div>

            <div className="overflow-y-auto flex-1 pr-1 space-y-4">
              {activeImportTab === 'sms' && (
                <form onSubmit={handleImportSMS} className="space-y-4">
                  <div>
                    <div className="flex justify-between items-center mb-2">
                      <label className="text-xs text-gray-400">
                        Paste M-Pesa SMS messages (one per line)
                      </label>
                      <button
                        type="button"
                        onClick={handlePasteClipboard}
                        className="text-xs text-[#3B82F6] hover:underline cursor-pointer"
                      >
                        Paste from clipboard
                      </button>
                    </div>
                    <textarea
                      value={smsInput}
                      onChange={(e) => setSmsInput(e.target.value)}
                      placeholder={[
                        'KSh1,500.00 sent to JOHN DOE 254712345678 on 22/10/23 at 10:30. Ref: ABC123XYZ. Fee: KSh25.00. Balance: KSh5,000.00',
                        'You have received KSh2,000.00 from JANE SMITH 254798765432 on 22/10/23 at 14:15. Ref: DEF456UVW. Balance: KSh7,000.00',
                        'KSh500.00 paid to KENYA POWER paybill 888888 on 21/10/23. Ref: GHI789RST. Fee: KSh0.00. Balance: KSh6,500.00',
                      ].join('\n\n')}
                      rows={8}
                      className="w-full bg-[#14141A] border border-[rgba(255,255,255,0.12)] rounded-lg p-3 text-sm text-white focus:outline-none focus:ring-2 focus:ring-[#3B82F6] resize-y"
                    />
                  </div>

                  <div className="flex justify-end gap-3 pt-4 border-t border-[rgba(255,255,255,0.1)]">
                    <button
                      type="button"
                      onClick={() => {
                        setShowImportModal(false);
                        setImportResult(null);
                      }}
                      className="px-4 py-2 bg-[rgba(255,255,255,0.1)] text-gray-300 rounded-lg hover:bg-[rgba(255,255,255,0.15)] transition-colors cursor-pointer"
                    >
                      Cancel
                    </button>
                    <button
                      type="submit"
                      disabled={importing || !smsInput.trim()}
                      className="px-5 py-2 bg-[#3B82F6] text-white font-semibold rounded-lg hover:bg-[#2563EB] transition-colors disabled:opacity-50 cursor-pointer"
                    >
                      {importing ? 'Importing...' : 'Import SMS'}
                    </button>
                  </div>
                </form>
              )}

              {activeImportTab === 'statement' && (
                <div className="space-y-4">
                  <div
                    onClick={() => fileInputRef.current?.click()}
                    onDragOver={(e) => {
                      e.preventDefault();
                      setIsDragging(true);
                    }}
                    onDragLeave={() => setIsDragging(false)}
                    onDrop={handleFileDrop}
                    className={`border-2 border-dashed rounded-xl p-6 text-center cursor-pointer transition-colors bg-[#14141A] ${
                      isDragging
                        ? 'border-[#3B82F6] bg-[#3B82F6]/10'
                        : 'border-[rgba(255,255,255,0.15)] hover:border-[#3B82F6]/60'
                    }`}
                  >
                    <input
                      type="file"
                      ref={fileInputRef}
                      onChange={handleFileChange}
                      accept=".csv,.txt,.pdf,.tsv"
                      className="hidden"
                    />
                    <Upload className="mx-auto mb-2 text-gray-400" size={28} aria-hidden />
                    {selectedFile ? (
                      <div>
                        <p className="text-sm font-semibold text-[#3B82F6]">{selectedFile.name}</p>
                        <p className="text-xs text-gray-400 mt-1">
                          {(selectedFile.size / 1024).toFixed(1)} KB — Click or drop to change
                        </p>
                      </div>
                    ) : (
                      <div>
                        <p className="text-sm font-semibold text-white">
                          Click or drag & drop Safaricom statement
                        </p>
                        <p className="text-xs text-gray-400 mt-1">
                          Supports CSV, TSV, and text statement exports
                        </p>
                      </div>
                    )}
                  </div>

                  {selectedFile && !statementPreview && (
                    <div className="flex justify-end gap-2">
                      <button
                        type="button"
                        onClick={handlePreviewStatement}
                        disabled={previewingStatement}
                        className="px-4 py-2 bg-white/10 hover:bg-white/15 text-white text-xs font-semibold rounded-lg transition-colors cursor-pointer disabled:opacity-50"
                      >
                        {previewingStatement ? 'Analyzing Statement...' : 'Preview Parsed Rows'}
                      </button>
                      <button
                        type="button"
                        onClick={handleCommitStatement}
                        disabled={importing}
                        className="px-5 py-2 bg-[#3B82F6] hover:bg-[#2563EB] text-white text-xs font-semibold rounded-lg transition-colors cursor-pointer disabled:opacity-50"
                      >
                        {importing ? 'Importing...' : 'Direct Import'}
                      </button>
                    </div>
                  )}

                  {statementPreview && (
                    <div className="space-y-3">
                      <div className="flex justify-between items-center">
                        <span className="text-xs font-semibold text-gray-300">
                          Found {statementPreview.length} M-Pesa transactions in file:
                        </span>
                        <button
                          type="button"
                          onClick={() => setStatementPreview(null)}
                          className="text-xs text-gray-400 hover:text-white cursor-pointer"
                        >
                          Clear Preview
                        </button>
                      </div>

                      <div className="max-h-56 overflow-y-auto border border-[rgba(255,255,255,0.1)] rounded-lg bg-[#14141A]">
                        <table className="w-full text-left text-xs">
                          <thead className="bg-[#1A1A22] text-gray-400 sticky top-0">
                            <tr>
                              <th className="p-2">Ref</th>
                              <th className="p-2">Type</th>
                              <th className="p-2">Recipient / Details</th>
                              <th className="p-2 text-right">Amount</th>
                            </tr>
                          </thead>
                          <tbody className="divide-y divide-[rgba(255,255,255,0.08)]">
                            {statementPreview.map((tx, idx) => (
                              <tr key={idx} className="hover:bg-white/[0.02]">
                                <td className="p-2 font-mono text-[11px] text-gray-200">
                                  {tx.transaction_ref}
                                </td>
                                <td className="p-2 text-[10px] uppercase font-semibold text-gray-400">
                                  {tx.transaction_type}
                                </td>
                                <td className="p-2 text-gray-300 truncate max-w-[180px]">
                                  {tx.recipient || tx.sender || 'Statement Entry'}
                                </td>
                                <td className="p-2 text-right font-mono font-semibold text-[#3B82F6]">
                                  {formatCurrency(tx.amount, tx.currency || selectedCurrency)}
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>

                      <div className="flex justify-end gap-2 pt-2">
                        <button
                          type="button"
                          onClick={handleCommitStatement}
                          disabled={importing}
                          className="px-5 py-2 bg-[#3B82F6] text-white font-semibold text-sm rounded-lg hover:bg-[#2563EB] transition-colors cursor-pointer disabled:opacity-50"
                        >
                          {importing ? 'Saving Transactions...' : `Import All (${statementPreview.length}) Transactions`}
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              )}

              {importResult && (
                <div className="bg-[#14141A] border border-[rgba(255,255,255,0.1)] rounded-lg p-4 space-y-2">
                  <div className="flex justify-between items-center">
                    <h4 className="font-semibold text-white">Import Result</h4>
                    <button
                      type="button"
                      onClick={() => setImportResult(null)}
                      className="text-gray-400 hover:text-white cursor-pointer"
                    >
                      <X size={16} />
                    </button>
                  </div>
                  <div className="grid grid-cols-4 gap-2 text-center">
                    <div className="bg-[#3B82F6]/20 p-2 rounded-lg">
                      <div className="text-2xl font-bold text-[#3B82F6]">{importResult.imported}</div>
                      <div className="text-xs text-gray-400">Imported</div>
                    </div>
                    <div className="bg-amber-500/20 p-2 rounded-lg">
                      <div className="text-2xl font-bold text-amber-400">{importResult.skipped}</div>
                      <div className="text-xs text-gray-400">Skipped</div>
                    </div>
                    <div className="bg-blue-500/20 p-2 rounded-lg">
                      <div className="text-2xl font-bold text-blue-400">{importResult.duplicates}</div>
                      <div className="text-xs text-gray-400">Duplicates</div>
                    </div>
                    <div className="bg-red-500/20 p-2 rounded-lg">
                      <div className="text-2xl font-bold text-red-400">{importResult.failed}</div>
                      <div className="text-xs text-gray-400">Failed</div>
                    </div>
                  </div>
                  {importResult.details && importResult.details.length > 0 && (
                    <div className="max-h-40 overflow-y-auto space-y-1">
                      {importResult.details.map((detail, idx) => (
                        <div key={idx} className="text-xs text-gray-300 flex justify-between gap-2">
                          <span>{detail.transaction_ref || detail.transaction_type}</span>
                          <span
                            className={`font-semibold ${
                              detail.status === 'imported'
                                ? 'text-[#3B82F6]'
                                : detail.status === 'failed'
                                  ? 'text-red-400'
                                  : 'text-amber-400'
                            }`}
                          >
                            {detail.status}
                          </span>
                          {detail.error_message && (
                            <span className="text-red-400">{detail.error_message}</span>
                          )}
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};

export default MpesaPage;
