import React, { useState, useEffect, useCallback } from 'react';
import { 
  Plus, 
  Search as SearchIcon, 
  X, 
  ExternalLink, 
  Hash, 
  Clock, 
  Trash2, 
  Loader2, 
  Share2, 
  LogOut, 
  User as UserIcon, 
  Activity, 
  CheckCircle,
  Database,
  RefreshCw,
  Pencil,
  Star,
  ChevronDown,
  Key,
  Copy,
  HelpCircle,
  ChevronUp,
  Check
} from 'lucide-react';
import { motion, AnimatePresence } from 'motion/react';
import { 
  signOut, 
  onAuthStateChanged,
  User,
  GoogleAuthProvider,
  signInWithPopup
} from 'firebase/auth';
import { 
  collection, 
  addDoc, 
  deleteDoc, 
  doc, 
  query, 
  orderBy, 
  onSnapshot,
  updateDoc
} from 'firebase/firestore';

import { auth, db } from './lib/firebase';
import { Link } from './types';
import { cn } from './lib/utils';
import { Logo } from './components/Logo';

type TabType = 'library' | 'explore' | 'prefs';

interface StarSelectorProps {
  currentStar: string | undefined;
  onSelect: (starType: string) => void;
}

function StarSelector({ currentStar, onSelect }: StarSelectorProps) {
  const [isOpen, setIsOpen] = useState(false);

  const starsList = [
    { key: 'yellow', color: 'text-amber-400 fill-amber-400', hoverBg: 'hover:bg-amber-50', label: 'Important', dotBg: 'bg-amber-400' },
    { key: 'blue', color: 'text-sky-400 fill-sky-400', hoverBg: 'hover:bg-sky-50', label: 'Read Later', dotBg: 'bg-sky-400' },
    { key: 'green', color: 'text-emerald-400 fill-emerald-400', hoverBg: 'hover:bg-emerald-50', label: 'Reference', dotBg: 'bg-emerald-400' },
    { key: 'red', color: 'text-rose-400 fill-rose-400', hoverBg: 'hover:bg-rose-50', label: 'Priority', dotBg: 'bg-rose-400' },
    { key: 'orange', color: 'text-orange-400 fill-orange-400', hoverBg: 'hover:bg-orange-50', label: 'Ideas', dotBg: 'bg-orange-400' },
  ];

  const currentStarInfo = starsList.find(s => s.key === currentStar);

  return (
    <div className="relative flex items-center shrink-0 select-none" onClick={(e) => e.stopPropagation()}>
      <button
        onClick={() => {
          if (currentStar && currentStar !== 'none') {
            onSelect('none');
          } else {
            onSelect('yellow');
          }
        }}
        className="p-1 rounded-lg hover:bg-slate-100 transition-colors"
        title="Toggle star (right-click or click arrow to categorize)"
        onContextMenu={(e) => {
          e.preventDefault();
          setIsOpen(!isOpen);
        }}
      >
        <Star 
          size={19} 
          className={currentStarInfo ? currentStarInfo.color : "text-slate-300 hover:text-amber-400"} 
          strokeWidth={currentStarInfo ? 1.5 : 2}
        />
      </button>
      <button
        onClick={() => setIsOpen(!isOpen)}
        className="p-0.5 rounded hover:bg-slate-100 text-slate-400 transition-colors -ml-1 flex items-center justify-center"
        title="Select star category"
      >
        <ChevronDown size={11} strokeWidth={2.5} />
      </button>

      {isOpen && (
        <>
          <div className="fixed inset-0 z-40" onClick={() => setIsOpen(false)} />
          <div className="absolute left-0 mt-7 w-48 bg-white rounded-xl border border-slate-200 shadow-lg py-1.5 z-50 animate-in fade-in slide-in-from-top-1 duration-100">
            <div className="px-3 py-1 text-[10px] font-bold text-slate-400 uppercase tracking-wider border-b border-slate-100 mb-1">
              Select Category
            </div>
            {starsList.map((s) => (
              <button
                key={s.key}
                onClick={() => {
                  onSelect(s.key);
                  setIsOpen(false);
                }}
                className={cn(
                  "w-full text-left px-3 py-2 text-xs font-semibold flex items-center gap-2 text-slate-700 transition-colors",
                  s.hoverBg,
                  currentStar === s.key ? "bg-slate-50 font-extrabold text-slate-900" : ""
                )}
              >
                <Star size={14} className={s.color} />
                <span>{s.label}</span>
              </button>
            ))}
            {currentStar && currentStar !== 'none' && (
              <button
                onClick={() => {
                  onSelect('none');
                  setIsOpen(false);
                }}
                className="w-full text-left px-3 py-2 text-xs font-semibold flex items-center gap-2 text-rose-600 hover:bg-rose-50 border-t border-slate-100 mt-1 transition-colors"
              >
                <Star size={14} className="text-slate-300" />
                <span>Clear Star</span>
              </button>
            )}
          </div>
        </>
      )}
    </div>
  );
}

const getAppsScriptTemplate = (origin: string) => `/**
 * LinkVault Incremental & Paginated Backup Script
 * Fetches modified links from LinkVault and updates Google Sheets & Drive.
 * 
 * SETUP INSTRUCTIONS:
 * Set the following in Script Properties (Settings -> Script Properties):
 * 1. API_URL      : ${origin}/api/backup
 * 2. BACKUP_TOKEN : [Your generated token from LinkVault]
 */

// 1. Configuration
const BACKUP_FOLDER_NAME = "LinkVault Backups";
const SPREADSHEET_NAME = "LinkVault Links";
const PAGE_LIMIT = 100; // Match backend pagination size

function runLinkVaultBackup() {
  const token = getBackupToken();
  if (!token) {
    Logger.log("Error: BACKUP_TOKEN is not set in Script Properties.");
    return;
  }

  const apiUrl = getApiUrl();
  if (!apiUrl) {
    Logger.log("Error: API_URL is not set in Script Properties.");
    return;
  }

  const executionStartTime = new Date().toISOString();
  const lastSyncTime = PropertiesService.getScriptProperties().getProperty("LAST_SYNC_TIME") || "";
  Logger.log("Starting backup. Last sync: " + (lastSyncTime || "NEVER"));

  const folder = getOrCreateFolder(BACKUP_FOLDER_NAME);
  const sheet = getOrCreateSheet(folder);
  const linkIdRowMap = buildLinkIdMap(sheet);
  
  let pageToken = "";
  let totalProcessed = 0;
  let newLinksCount = 0;
  let updatedLinksCount = 0;
  let allFetchedLinks = [];

  do {
    Logger.log("Fetching page of links...");
    const pageData = fetchPage(token, lastSyncTime, pageToken);
    
    if (!pageData || !pageData.links) {
      Logger.log("Failed to retrieve links.");
      break;
    }
    
    const links = pageData.links;
    if (links.length === 0) {
      break;
    }

    allFetchedLinks = allFetchedLinks.concat(links);
    totalProcessed += links.length;

    links.forEach(link => {
      const rowValues = [
        link.id,
        link.title || "",
        link.url || "",
        link.description || "",
        link.tags ? link.tags.join(", ") : "",
        link.star || "none",
        link.created_at ? formatDate(link.created_at) : "",
        link.updated_at ? formatDate(link.updated_at) : ""
      ];

      if (linkIdRowMap.hasOwnProperty(link.id)) {
        const rowNum = linkIdRowMap[link.id];
        sheet.getRange(rowNum, 1, 1, rowValues.length).setValues([rowValues]);
        updatedLinksCount++;
      } else {
        sheet.appendRow(rowValues);
        const newRowNum = sheet.getLastRow();
        linkIdRowMap[link.id] = newRowNum;
        newLinksCount++;
      }
    });

    pageToken = pageData.next_page_token || "";
  } while (pageToken !== "");

  Logger.log("Sync complete. Total: " + totalProcessed + ". New: " + newLinksCount + ". Updated: " + updatedLinksCount);

  if (allFetchedLinks.length > 0) {
    writeRawArchive(folder, allFetchedLinks);
  }

  PropertiesService.getScriptProperties().setProperty("LAST_SYNC_TIME", executionStartTime);
}

function getBackupToken() {
  return PropertiesService.getScriptProperties().getProperty("BACKUP_TOKEN");
}

function getApiUrl() {
  return PropertiesService.getScriptProperties().getProperty("API_URL");
}

function fetchPage(token, since, pageToken) {
  const apiUrl = getApiUrl();
  let url = apiUrl + "?limit=" + PAGE_LIMIT;
  if (since) {
    url += "&since=" + encodeURIComponent(since);
  }
  if (pageToken) {
    url += "&page_token=" + encodeURIComponent(pageToken);
  }

  const options = {
    method: "get",
    headers: {
      "Authorization": "Bearer " + token,
      "Accept": "application/json"
    },
    muteHttpExceptions: true
  };
  
  try {
    const response = UrlFetchApp.fetch(url, options);
    const code = response.getResponseCode();
    if (code !== 200) {
      Logger.log("API error " + code + ": " + response.getContentText());
      return null;
    }
    return JSON.parse(response.getContentText());
  } catch (e) {
    Logger.log("Fetch error: " + e.toString());
    return null;
  }
}

function getOrCreateFolder(name) {
  const folders = DriveApp.getFoldersByName(name);
  if (folders.hasNext()) {
    return folders.next();
  }
  return DriveApp.createFolder(name);
}

function getOrCreateSheet(parentFolder) {
  const files = parentFolder.getFilesByName(SPREADSHEET_NAME);
  let ss;
  
  if (files.hasNext()) {
    ss = SpreadsheetApp.open(files.next());
  } else {
    // Create new Google Sheet
    ss = SpreadsheetApp.create(SPREADSHEET_NAME);
    // Move it to our backup folder
    const file = DriveApp.getFileById(ss.getId());
    file.moveTo(parentFolder);
  }
  
  const sheet = ss.getSheets()[0];
  
  if (sheet.getLastRow() === 0) {
    const headers = ["Link ID", "Title", "URL", "Description", "Tags", "Star", "Saved Date", "Last Modified"];
    sheet.appendRow(headers);
    const headerRange = sheet.getRange(1, 1, 1, headers.length);
    headerRange.setFontWeight("bold");
    headerRange.setBackground("#f1f5f9");
    headerRange.setFontColor("#0f172a");
    sheet.setFrozenRows(1);
    
    for (let i = 1; i <= headers.length; i++) {
      sheet.autoResizeColumn(i);
    }
  }
  
  return sheet;
}

function buildLinkIdMap(sheet) {
  const lastRow = sheet.getLastRow();
  const map = {};
  if (lastRow < 2) return map;

  const ids = sheet.getRange(2, 1, lastRow - 1, 1).getValues();
  for (let i = 0; i < ids.length; i++) {
    const id = ids[i][0];
    if (id) {
      map[id] = i + 2;
    }
  }
  return map;
}

function writeRawArchive(parentFolder, links) {
  const archivesFolders = parentFolder.getFoldersByName("raw_archives");
  let archivesFolder;
  if (archivesFolders.hasNext()) {
    archivesFolder = archivesFolders.next();
  } else {
    archivesFolder = parentFolder.createFolder("raw_archives");
  }
  
  const today = Utilities.formatDate(new Date(), Session.getScriptTimeZone(), "yyyy-MM-dd-HHmmss");
  const filename = "links_delta_" + today + ".json";
  const blob = Utilities.newBlob(JSON.stringify(links, null, 2), MimeType.JSON, filename);
  archivesFolder.createFile(blob);
}

function formatDate(isoString) {
  if (!isoString) return "";
  try {
    const d = new Date(isoString);
    return Utilities.formatDate(d, Session.getScriptTimeZone(), "yyyy-MM-dd HH:mm:ss");
  } catch (e) {
    return isoString;
  }
}
`;

export default function App() {
  // Auth state
  const [user, setUser] = useState<User | null>(null);
  const [authLoading, setAuthLoading] = useState(true);
  const [authError, setAuthError] = useState<string | null>(null);
  const [loadingAuthAction, setLoadingAuthAction] = useState(false);

  // Tab State
  const [activeTab, setActiveTab] = useState<TabType>(() => {
    const hash = window.location.hash.replace('#', '');
    const validTabs: TabType[] = ['library', 'explore', 'prefs'];
    return validTabs.includes(hash as TabType) ? (hash as TabType) : 'library';
  });

  // Synchronize Tab State with URL Hash (adds back button support)
  useEffect(() => {
    const handleHashChange = () => {
      const hash = window.location.hash.replace('#', '');
      const validTabs: TabType[] = ['library', 'explore', 'prefs'];
      if (validTabs.includes(hash as TabType)) {
        setActiveTab(hash as TabType);
      } else {
        setActiveTab('library');
        if (hash !== 'library' && hash !== '') {
          window.location.hash = 'library';
        }
      }
    };

    window.addEventListener('hashchange', handleHashChange);
    
    // Sync hash on mount if it's empty
    const currentHash = window.location.hash.replace('#', '');
    const validTabs: TabType[] = ['library', 'explore', 'prefs'];
    if (!validTabs.includes(currentHash as TabType)) {
      window.location.hash = 'library';
    }

    return () => window.removeEventListener('hashchange', handleHashChange);
  }, []);

  // App logic state
  const [links, setLinks] = useState<Link[]>([]);
  const [searchInputValue, setSearchInputValue] = useState('');
  const [searchQuery, setSearchQuery] = useState('');

  // Debounce search input to avoid filtering on every keystroke
  useEffect(() => {
    const timer = setTimeout(() => {
      setSearchQuery(searchInputValue);
    }, 300); // 300ms debounce delay

    return () => clearTimeout(timer);
  }, [searchInputValue]);

  const [selectedStarFilter, setSelectedStarFilter] = useState<'all' | 'starred' | 'yellow' | 'blue' | 'green' | 'red' | 'orange'>('all');
  const [isAdding, setIsAdding] = useState(false);
  const [newUrl, setNewUrl] = useState('');
  const [newNotes, setNewNotes] = useState('');
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [isOnline, setIsOnline] = useState(navigator.onLine);
  const [pendingLinks, setPendingLinks] = useState<string[]>(() => {
    try {
      const saved = localStorage.getItem('pending_links');
      return saved ? JSON.parse(saved) : [];
    } catch {
      return [];
    }
  });
  const [isProcessingPending, setIsProcessingPending] = useState(false);
  const [reprocessingLinkId, setReprocessingLinkId] = useState<string | null>(null);

  // Edit Link State
  const [editingLink, setEditingLink] = useState<Link | null>(null);
  const [editTitle, setEditTitle] = useState('');
  const [editDescription, setEditDescription] = useState('');
  const [editTags, setEditTags] = useState('');
  const [editNotes, setEditNotes] = useState('');
  const [isSavingEdit, setIsSavingEdit] = useState(false);
  const [editError, setEditError] = useState<string | null>(null);
  const [expandedLinkId, setExpandedLinkId] = useState<string | null>(null);

  // Backup pull state
  const [backupTokens, setBackupTokens] = useState<any[]>([]);
  const [isLoadingBackupTokens, setIsLoadingBackupTokens] = useState(false);
  const [isCreatingBackupToken, setIsCreatingBackupToken] = useState(false);
  const [backupTokenError, setBackupTokenError] = useState<string | null>(null);
  const [newTokenName, setNewTokenName] = useState('');
  const [generatedToken, setGeneratedToken] = useState<string | null>(null);
  const [generatedTokenName, setGeneratedTokenName] = useState('');
  const [copiedToken, setCopiedToken] = useState(false);
  const [showAppsScriptGuide, setShowAppsScriptGuide] = useState(false);
  const [copiedScript, setCopiedScript] = useState(false);

  const fetchBackupTokens = async () => {
    if (!user) return;
    setIsLoadingBackupTokens(true);
    setBackupTokenError(null);
    try {
      const idToken = await user.getIdToken();
      const resp = await fetch('/api/prefs/backup-tokens', {
        headers: {
          'Authorization': `Bearer ${idToken}`
        }
      });
      if (!resp.ok) {
        throw new Error('Failed to fetch backup tokens');
      }
      const data = await resp.json();
      setBackupTokens(Array.isArray(data) ? data : []);
    } catch (err: any) {
      setBackupTokenError(err.message || 'Error loading backup tokens');
    } finally {
      setIsLoadingBackupTokens(false);
    }
  };

  const handleCreateBackupToken = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!user) return;
    setIsCreatingBackupToken(true);
    setBackupTokenError(null);
    setGeneratedToken(null);
    try {
      const idToken = await user.getIdToken();
      const resp = await fetch('/api/prefs/backup-tokens', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Authorization': `Bearer ${idToken}`
        },
        body: JSON.stringify({ name: newTokenName.trim() || 'Google Apps Script Backup' })
      });
      if (!resp.ok) {
        throw new Error('Failed to create backup token');
      }
      const data = await resp.json();
      setGeneratedToken(data.token);
      setGeneratedTokenName(data.name);
      setNewTokenName('');
      await fetchBackupTokens();
    } catch (err: any) {
      setBackupTokenError(err.message || 'Error creating backup token');
    } finally {
      setIsCreatingBackupToken(false);
    }
  };

  const handleDeleteBackupToken = async (tokenId: string) => {
    if (!user) return;
    if (!confirm('Are you sure you want to revoke this backup token? Any script using it will fail to connect.')) {
      return;
    }
    setBackupTokenError(null);
    try {
      const idToken = await user.getIdToken();
      const resp = await fetch(`/api/prefs/backup-tokens?id=${tokenId}`, {
        method: 'DELETE',
        headers: {
          'Authorization': `Bearer ${idToken}`
        }
      });
      if (!resp.ok) {
        throw new Error('Failed to revoke backup token');
      }
      await fetchBackupTokens();
      if (generatedToken) {
        setGeneratedToken(null);
      }
    } catch (err: any) {
      setBackupTokenError(err.message || 'Error revoking backup token');
    }
  };

  useEffect(() => {
    if (user && activeTab === 'prefs') {
      fetchBackupTokens();
    }
  }, [user, activeTab]);

  // Prefill edit form when editingLink changes
  useEffect(() => {
    if (editingLink) {
      setEditTitle(editingLink.title || '');
      setEditDescription(editingLink.description || '');
      setEditTags(editingLink.tags ? editingLink.tags.join(', ') : '');
      setEditNotes(editingLink.notes || '');
      setEditError(null);
    }
  }, [editingLink]);

  // Listen to network online status dynamically
  useEffect(() => {
    const handleOnline = () => setIsOnline(true);
    const handleOffline = () => setIsOnline(false);
    window.addEventListener('online', handleOnline);
    window.addEventListener('offline', handleOffline);
    return () => {
      window.removeEventListener('online', handleOnline);
      window.removeEventListener('offline', handleOffline);
    };
  }, []);

  // Listen for Auth changes
  useEffect(() => {
    const unsubscribe = onAuthStateChanged(auth, (currentUser) => {
      setUser(currentUser);
      setAuthLoading(false);
    });
    return unsubscribe;
  }, []);

  // Synchronize Firestore links in real-time when logged in
  useEffect(() => {
    if (!user) {
      setLinks([]);
      return;
    }

    const q = query(
      collection(db, 'users', user.uid, 'links'),
      orderBy('created_at', 'desc')
    );

    const unsubscribe = onSnapshot(q, (snapshot) => {
      const fetchedLinks: Link[] = [];
      snapshot.forEach((doc) => {
        fetchedLinks.push({ id: doc.id, ...doc.data() } as Link);
      });
      setLinks(fetchedLinks);
    }, (err) => {
      console.error('Firestore subscription error:', err);
    });

    return unsubscribe;
  }, [user]);

  // Persist pending offline links
  useEffect(() => {
    try {
      localStorage.setItem('pending_links', JSON.stringify(pendingLinks));
    } catch (err) {
      console.error('Failed to save pending links to storage:', err);
    }
  }, [pendingLinks]);

  // Handle share target redirect & cache it if user is not logged in yet
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const urlParam = params.get('url');
    const textParam = params.get('text');
    
    // Find the URL (could be in urlParam, or in textParam)
    const rawUrl = urlParam || textParam || '';
    const match = rawUrl.match(/https?:\/\/[^\s]+/);
    const shared = match ? match[0] : '';

    if (shared) {
      localStorage.setItem('shared_url_pending', shared);
      // Clean up URL parameters
      window.history.replaceState({}, '', '/');
    }
  }, []);

  // Pop pending shared URL once user logs in
  useEffect(() => {
    if (user) {
      const pendingShared = localStorage.getItem('shared_url_pending');
      if (pendingShared) {
        setNewUrl(pendingShared);
        setIsAdding(true);
        localStorage.removeItem('shared_url_pending');
      }
    }
  }, [user]);

  const handleGoogleSignIn = async () => {
    setAuthError(null);
    setLoadingAuthAction(true);
    const provider = new GoogleAuthProvider();
    try {
      await signInWithPopup(auth, provider);
    } catch (err: any) {
      console.error('Google Auth error:', err);
      if (err.code === 'auth/popup-closed-by-user') {
        setAuthError('Sign-in popup was closed before completing. Please try again.');
      } else {
        setAuthError(err.message || 'Failed to sign in with Google.');
      }
    } finally {
      setLoadingAuthAction(false);
    }
  };

  const [isClearingCache, setIsClearingCache] = useState(false);

  const handleForceUpdate = async () => {
    setIsClearingCache(true);
    try {
      if ('caches' in window) {
        const keys = await caches.keys();
        for (const key of keys) {
          await caches.delete(key);
        }
      }
      if ('serviceWorker' in navigator) {
        const registrations = await navigator.serviceWorker.getRegistrations();
        for (const registration of registrations) {
          await registration.unregister();
        }
      }
      window.location.href = window.location.origin + window.location.pathname + '?cb=' + Date.now() + window.location.hash;
    } catch (err) {
      console.error('Failed to clear cache and update:', err);
      window.location.reload();
    } finally {
      setIsClearingCache(false);
    }
  };

  const handleSignOut = async () => {
    if (!confirm('Are you sure you want to sign out?')) return;
    try {
      await signOut(auth);
      window.location.hash = 'library';
    } catch (err) {
      console.error('Sign out error:', err);
    }
  };

  const handleAddLink = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newUrl || !user) return;

    const formattedUrl = newUrl.trim();
    const isDuplicate = links.some(link => link.url.toLowerCase() === formattedUrl.toLowerCase());
    if (isDuplicate) {
      setError("This URL is already saved in your vault.");
      return;
    }

    const isPendingDuplicate = pendingLinks.some(url => url.toLowerCase() === formattedUrl.toLowerCase());
    if (isPendingDuplicate) {
      setError("This URL is already in your offline processing queue.");
      return;
    }

    setIsLoading(true);
    setError(null);

    // If offline, queue immediately in pending local storage
    if (!navigator.onLine) {
      if (!pendingLinks.includes(newUrl)) {
        setPendingLinks(prev => [...prev, newUrl]);
      }
      setNewUrl('');
      setNewNotes('');
      setIsAdding(false);
      setIsLoading(false);
      return;
    }

    try {
      // 1. Get Firebase ID token and call Go backend
      const idToken = await user.getIdToken();
      const resp = await fetch('/api/links', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Authorization': `Bearer ${idToken}`
        },
        body: JSON.stringify({ url: newUrl })
      });

      if (!resp.ok) {
        const data = await resp.json().catch(() => ({}));
        throw new Error(data.error || 'Failed to analyze URL');
      }

      const analysis = await resp.json();

      // 2. Save directly to user's Firestore collection
      await addDoc(collection(db, 'users', user.uid, 'links'), {
        url: newUrl,
        title: analysis.title || newUrl,
        description: analysis.description || '',
        tags: analysis.tags || [],
        notes: newNotes.trim(),
        created_at: analysis.created_at || new Date().toISOString(),
        favicon: analysis.favicon || ''
      });
      
      setNewUrl('');
      setNewNotes('');
      setIsAdding(false);
    } catch (err: any) {
      console.error('Failed to add link:', err);
      setError(err.message || 'Failed to process link. Saving as offline pending link.');
      // Fallback: Queue as offline pending link
      if (!pendingLinks.includes(newUrl)) {
        setPendingLinks(prev => [...prev, newUrl]);
      }
      setNewUrl('');
      setNewNotes('');
      setIsAdding(false);
    } finally {
      setIsLoading(false);
    }
  };

  const processPendingLinks = async () => {
    if (pendingLinks.length === 0 || !user) return;
    if (!navigator.onLine) {
      setError('You are currently offline. Please connect to the internet to process pending links!');
      return;
    }
    
    setIsProcessingPending(true);
    setError(null);
    const successfullyProcessed: string[] = [];
    
    const idToken = await user.getIdToken();
    for (const url of pendingLinks) {
      try {
        const resp = await fetch('/api/links', {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'Authorization': `Bearer ${idToken}`
          },
          body: JSON.stringify({ url })
        });
        
        if (!resp.ok) {
          console.error(`Failed to process: ${url}`);
          continue;
        }

        const analysis = await resp.json();
        
        await addDoc(collection(db, 'users', user.uid, 'links'), {
          url,
          title: analysis.title || url,
          description: analysis.description || '',
          tags: analysis.tags || [],
          created_at: analysis.created_at || new Date().toISOString(),
          favicon: analysis.favicon || ''
        });
        successfullyProcessed.push(url);
      } catch (err) {
        console.error(`Connection error processing: ${url}`, err);
        break; // Stop and retry later on subsequent connection
      }
    }
    
    setPendingLinks(prev => prev.filter(item => !successfullyProcessed.includes(item)));
    setIsProcessingPending(false);
  };

  const handleDelete = async (id: string) => {
    if (!user) return;
    if (!confirm('Are you sure you want to delete this link?')) return;
    try {
      await deleteDoc(doc(db, 'users', user.uid, 'links', id));
    } catch (err) {
      console.error('Delete error:', err);
    }
  };

  const handleUpdateLink = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editingLink || !user) return;
    
    setIsSavingEdit(true);
    setEditError(null);
    
    try {
      const docRef = doc(db, 'users', user.uid, 'links', editingLink.id);
      
      const tagsArray = editTags
        .split(',')
        .map(t => t.trim())
        .filter(t => t.length > 0);
      
      await updateDoc(docRef, {
        title: editTitle,
        description: editDescription,
        tags: tagsArray,
        notes: editNotes.trim(),
        updated_at: new Date().toISOString()
      });
      
      setEditingLink(null);
    } catch (err: any) {
      console.error("Error updating link:", err);
      setEditError(err.message || "Failed to update link");
    } finally {
      setIsSavingEdit(false);
    }
  };

  const handleReprocess = async (link: Link) => {
    if (!user) return;
    if (!navigator.onLine) {
      alert('You are currently offline. Please connect to the internet to reprocess links!');
      return;
    }

    setReprocessingLinkId(link.id);
    try {
      const idToken = await user.getIdToken();
      const resp = await fetch('/api/links', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Authorization': `Bearer ${idToken}`
        },
        body: JSON.stringify({ url: link.url })
      });

      if (!resp.ok) {
        const data = await resp.json().catch(() => ({}));
        throw new Error(data.error || 'Failed to reprocess link');
      }

      const analysis = await resp.json();

      await updateDoc(doc(db, 'users', user.uid, 'links', link.id), {
        title: analysis.title || link.url,
        description: analysis.description || '',
        tags: analysis.tags || [],
        updated_at: new Date().toISOString(),
        favicon: analysis.favicon || ''
      });
    } catch (err: any) {
      console.error('Failed to reprocess link:', err);
      alert(err.message || 'Failed to reprocess link.');
    } finally {
      setReprocessingLinkId(null);
    }
  };

  const handleSelectStar = async (linkId: string, starType: string) => {
    if (!user) return;
    try {
      // Snappily update local state
      setLinks(prev => prev.map(l => l.id === linkId ? { ...l, star: starType } : l));
      
      const docRef = doc(db, 'users', user.uid, 'links', linkId);
      await updateDoc(docRef, {
        star: starType,
        updated_at: new Date().toISOString()
      });
    } catch (err) {
      console.error("Error setting star type:", err);
    }
  };

  // Perform client-side filtering on links matching search query and star filter
  const filteredLinks = links.filter((link) => {
    if (selectedStarFilter === 'starred') {
      if (!link.star || link.star === 'none') return false;
    } else if (selectedStarFilter !== 'all') {
      if (link.star !== selectedStarFilter) return false;
    }

    const q = searchQuery.toLowerCase();
    return (
      link.title.toLowerCase().includes(q) ||
      link.description.toLowerCase().includes(q) ||
      link.tags.some(t => t.toLowerCase().includes(q)) ||
      link.url.toLowerCase().includes(q)
    );
  });

  // Calculate unique tags & counts for Explore tab
  const getTagsData = () => {
    const counts: { [key: string]: number } = {};
    links.forEach(l => {
      l.tags.forEach(tag => {
        const clean = tag.replace(/\s+/g, '').toLowerCase();
        counts[clean] = (counts[clean] || 0) + 1;
      });
    });
    return Object.entries(counts).sort((a, b) => b[1] - a[1]);
  };

  if (authLoading) {
    return (
      <div className="min-h-dvh bg-slate-50 flex flex-col items-center justify-center">
        <Logo size={48} className="animate-pulse" />
        <Loader2 className="animate-spin text-indigo-600 mt-6" size={24} />
      </div>
    );
  }

  // Authentication Interface
  if (!user) {
    return (
      <div className="min-h-dvh bg-slate-50 flex flex-col justify-center py-12 sm:px-6 lg:px-8 font-sans px-4">
        <div className="sm:mx-auto sm:w-full sm:max-w-md flex flex-col items-center">
          <Logo size={48} className="mb-4" />
          <h2 className="text-center text-3xl font-black tracking-tight text-slate-800">
            Welcome to LinkVault
          </h2>
          <p className="mt-2 text-center text-sm text-slate-500 font-medium max-w-xs">
            Securely store and organize your links with Gemini AI analysis.
          </p>
        </div>

        <div className="mt-8 sm:mx-auto sm:w-full sm:max-w-md">
          <div className="bg-white py-8 px-4 shadow-xl shadow-slate-200/50 rounded-2xl border border-slate-200/80 sm:px-10 flex flex-col items-center">
            
            {authError && (
              <div className="w-full text-rose-500 text-xs font-semibold bg-rose-50 p-3.5 rounded-xl border border-rose-100 flex items-start gap-2.5 mb-5">
                <span className="font-bold shrink-0">⚠️</span>
                <span>{authError}</span>
              </div>
            )}

            <button
              onClick={handleGoogleSignIn}
              disabled={loadingAuthAction}
              className="w-full bg-white hover:bg-slate-50 text-slate-700 font-bold py-3.5 px-4 rounded-xl flex items-center justify-center gap-3 transition-all border border-slate-200/80 shadow-xs hover:shadow-md active:scale-[0.98] disabled:opacity-50"
            >
              {loadingAuthAction ? (
                <Loader2 className="animate-spin text-indigo-600" size={18} />
              ) : (
                <>
                  <svg className="w-5 h-5 shrink-0" viewBox="0 0 24 24">
                    <path
                      fill="#4285F4"
                      d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92c-.26 1.37-1.04 2.53-2.21 3.31v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.09z"
                    />
                    <path
                      fill="#34A853"
                      d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z"
                    />
                    <path
                      fill="#FBBC05"
                      d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.06H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.94l2.85-2.22.81-.63z"
                    />
                    <path
                      fill="#EA4335"
                      d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.06l3.66 2.84c.87-2.6 3.3-4.52 6.16-4.52z"
                    />
                  </svg>
                  <span className="text-sm tracking-wide text-slate-700 font-medium">
                    Sign in with Google
                  </span>
                </>
              )}
            </button>
          </div>
        </div>
      </div>
    );
  }

  // Main Dashboard App
  return (
    <div className="min-h-dvh bg-slate-50 text-slate-900 font-sans flex flex-col pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)]">
      {/* Header Section */}
      <header className="bg-white px-4 pt-6 pb-4 border-b border-slate-200 shadow-xs sticky top-0 z-40">
        <div className="flex justify-between items-center">
          <div className="flex items-center gap-3">
            <Logo size={28} />
            <h1 className="text-xl font-black tracking-tight text-slate-800">LinkVault</h1>
          </div>
          <div className="flex gap-3">
            <button 
              onClick={() => setIsAdding(true)}
              className="w-10 h-10 rounded-full bg-slate-100 flex items-center justify-center text-slate-600 hover:bg-slate-200 transition-colors active:scale-95 border border-slate-200/50"
            >
              <Plus size={20} strokeWidth={2.5} />
            </button>
          </div>
        </div>
        
        {/* Search Bar - only shown on Library or Explore tabs */}
        {(activeTab === 'library' || activeTab === 'explore') && (
          <div className="mt-4 relative">
            <div className="absolute inset-y-0 left-3 flex items-center pointer-events-none">
              <SearchIcon className="w-4 h-4 text-slate-400" strokeWidth={2.5} />
            </div>
            <input 
              type="text" 
              placeholder={`Search ${links.length || ''} links...`}
              value={searchInputValue}
              onChange={(e) => setSearchInputValue(e.target.value)}
              className="w-full bg-slate-100 border-none rounded-lg py-2.5 pl-10 pr-4 text-sm focus:ring-2 focus:ring-indigo-500 outline-none transition-shadow placeholder:text-slate-400 font-medium"
            />
          </div>
        )}

        {/* Star Filtering Pills */}
        {activeTab === 'library' && (
          <div className="mt-3 flex items-center gap-2 overflow-x-auto pb-1.5 scrollbar-none">
            <button
              onClick={() => setSelectedStarFilter('all')}
              className={cn(
                "px-3 py-1.5 rounded-full text-xs font-bold transition-all flex items-center gap-1.5 shrink-0 border",
                selectedStarFilter === 'all' 
                  ? "bg-slate-800 text-white border-slate-800" 
                  : "bg-white text-slate-600 border-slate-200 hover:bg-slate-50"
              )}
            >
              All Links
            </button>
            <button
              onClick={() => setSelectedStarFilter('starred')}
              className={cn(
                "px-3 py-1.5 rounded-full text-xs font-bold transition-all flex items-center gap-1.5 shrink-0 border",
                selectedStarFilter === 'starred' 
                  ? "bg-amber-500 text-white border-amber-500" 
                  : "bg-white text-slate-600 border-slate-200 hover:bg-slate-50"
              )}
            >
              <Star size={13} className={selectedStarFilter === 'starred' ? "fill-white text-white" : "fill-amber-400 text-amber-400"} />
              Starred
            </button>
            <button
              onClick={() => setSelectedStarFilter('yellow')}
              className={cn(
                "px-3 py-1.5 rounded-full text-xs font-bold transition-all flex items-center gap-1.5 shrink-0 border",
                selectedStarFilter === 'yellow' 
                  ? "bg-amber-100 text-amber-800 border-amber-300" 
                  : "bg-amber-50/40 text-amber-700 border-amber-200/50 hover:bg-amber-50"
              )}
            >
              <span className="w-2 h-2 rounded-full bg-amber-400" />
              Important
            </button>
            <button
              onClick={() => setSelectedStarFilter('blue')}
              className={cn(
                "px-3 py-1.5 rounded-full text-xs font-bold transition-all flex items-center gap-1.5 shrink-0 border",
                selectedStarFilter === 'blue' 
                  ? "bg-sky-100 text-sky-800 border-sky-300" 
                  : "bg-sky-50/40 text-sky-700 border-sky-200/50 hover:bg-sky-50"
              )}
            >
              <span className="w-2 h-2 rounded-full bg-sky-400" />
              Read Later
            </button>
            <button
              onClick={() => setSelectedStarFilter('green')}
              className={cn(
                "px-3 py-1.5 rounded-full text-xs font-bold transition-all flex items-center gap-1.5 shrink-0 border",
                selectedStarFilter === 'green' 
                  ? "bg-emerald-100 text-emerald-800 border-emerald-300" 
                  : "bg-emerald-50/40 text-emerald-700 border-emerald-200/50 hover:bg-emerald-50"
              )}
            >
              <span className="w-2 h-2 rounded-full bg-emerald-400" />
              Reference
            </button>
            <button
              onClick={() => setSelectedStarFilter('red')}
              className={cn(
                "px-3 py-1.5 rounded-full text-xs font-bold transition-all flex items-center gap-1.5 shrink-0 border",
                selectedStarFilter === 'red' 
                  ? "bg-rose-100 text-rose-800 border-rose-300" 
                  : "bg-rose-50/40 text-rose-700 border-rose-200/50 hover:bg-rose-50"
              )}
            >
              <span className="w-2 h-2 rounded-full bg-rose-400" />
              Priority
            </button>
            <button
              onClick={() => setSelectedStarFilter('orange')}
              className={cn(
                "px-3 py-1.5 rounded-full text-xs font-bold transition-all flex items-center gap-1.5 shrink-0 border",
                selectedStarFilter === 'orange' 
                  ? "bg-orange-100 text-orange-800 border-orange-300" 
                  : "bg-orange-50/40 text-orange-700 border-orange-200/50 hover:bg-orange-50"
              )}
            >
              <span className="w-2 h-2 rounded-full bg-orange-400" />
              Ideas
            </button>
          </div>
        )}
      </header>

      {/* Content Area */}
      <main className="flex-1 overflow-y-auto pb-24">
        {/* Connection Notifications */}
        {!isOnline && (
          <div className="mx-4 mt-4">
            <div className="bg-slate-800 rounded-xl p-4 flex items-center justify-between shadow-xs border border-slate-700/50">
              <div>
                <p className="text-white font-semibold text-sm">Offline Mode Active</p>
                <p className="text-slate-300 text-xs">Viewing cache; saves will be queued locally</p>
              </div>
              <div className="w-2.5 h-2.5 bg-amber-400 rounded-full animate-pulse" />
            </div>
          </div>
        )}

        {/* Global Pending Queue Banner (on Library) */}
        {activeTab === 'library' && pendingLinks.length > 0 && (
          <div className="mx-4 mt-4">
            <div className="bg-indigo-600 rounded-xl p-4 flex items-center justify-between shadow-md">
              <div className="flex items-center gap-3">
                {isProcessingPending ? (
                  <Loader2 className="w-5 h-5 text-indigo-200 animate-spin" />
                ) : (
                  <div className="w-2.5 h-2.5 bg-amber-400 rounded-full animate-ping shrink-0" />
                )}
                <div>
                  <p className="text-white font-semibold text-sm leading-tight">
                    {pendingLinks.length} link{pendingLinks.length > 1 ? 's' : ''} pending process
                  </p>
                  <p className="text-indigo-100 text-xs mt-0.5">
                    {isProcessingPending ? 'AI is generating metadata...' : 'Tap below to batch sync with Gemini AI'}
                  </p>
                </div>
              </div>
              <button 
                onClick={processPendingLinks}
                disabled={isProcessingPending}
                className="bg-white/20 hover:bg-white/30 text-white text-[10px] font-bold py-2 px-4 rounded-lg backdrop-blur-sm transition-colors active:scale-95 uppercase tracking-wider disabled:opacity-50"
              >
                {isProcessingPending ? 'Syncing...' : 'PROCESS NOW'}
              </button>
            </div>
          </div>
        )}

        {/* Dynamic Tab Views */}
        <AnimatePresence mode="wait">
          {activeTab === 'library' && (
            <motion.div
              key="library"
              initial={{ opacity: 0, y: 10 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -10 }}
              className="mt-6 px-4 space-y-4"
            >
              <h2 className="text-[10px] font-bold text-slate-400 uppercase tracking-[0.2em] px-1">
                {searchQuery ? 'Search Results' : 'Recent Saves'}
              </h2>
              
              <div className="space-y-4">
                <AnimatePresence mode="popLayout">
                  {filteredLinks.map((link) => (
                    <motion.div
                      key={link.id}
                      layout
                      initial={{ opacity: 0, y: 10 }}
                      animate={{ opacity: 1, y: 0 }}
                      exit={{ opacity: 0, scale: 0.98 }}
                      onClick={() => setExpandedLinkId(prev => prev === link.id ? null : link.id)}
                      className="bg-white rounded-xl border border-slate-200 p-4 active:bg-slate-50 transition-colors cursor-pointer group shadow-xs border-b-2 border-b-slate-200/60"
                    >
                      <div className="flex flex-col md:flex-row md:justify-between md:items-start">
                        <div className="flex items-start gap-2.5 flex-1 min-w-0 md:pr-4 w-full">
                          <StarSelector 
                            currentStar={link.star} 
                            onSelect={(starType) => handleSelectStar(link.id, starType)} 
                          />
                          <div className="flex-1 min-w-0">
                            <div className="flex items-center justify-between mb-1">
                              <h3 className="font-semibold text-slate-800 hover:text-indigo-600 transition-colors leading-tight truncate pr-2 flex items-center gap-2">
                                {link.favicon ? (
                                  <img 
                                    src={link.favicon} 
                                    alt="" 
                                    className="w-4 h-4 rounded-xs object-contain shrink-0" 
                                  />
                                ) : (
                                  <svg className="w-4 h-4 text-slate-400 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" strokeWidth="2.5">
                                    <path strokeLinecap="round" strokeLinejoin="round" d="M12 21a9.004 9.004 0 008.716-6.747M12 21a9.004 9.004 0 01-8.716-6.747M12 21c2.485 0 4.5-4.03 4.5-9S14.485 3 12 3m0 18c-2.485 0-4.5-4.03-4.5-9S9.515 3 12 3m0 0a8.997 8.997 0 017.843 4.582M12 3a8.997 8.997 0 00-7.843 4.582m15.686 0A11.953 11.953 0 0112 10.5c-2.998 0-5.74-1.1-7.843-2.918m15.686 0A8.959 8.959 0 0121 12c0 .778-.099 1.533-.284 2.253m0 0A17.919 17.919 0 0112 16.5c-3.162 0-6.133-.815-8.716-2.247m0 0A9.015 9.015 0 013 12c0-.778.099-1.533.284-2.253" />
                                  </svg>
                                )}
                                <a href={link.url} target="_blank" rel="noopener noreferrer" onClick={(e) => e.stopPropagation()}>
                                  {link.title}
                                </a>
                              </h3>
                            </div>
                            <p className="text-[11px] font-medium text-slate-400 truncate mb-2 flex items-center gap-1.5 flex-wrap">
                              <span>
                                {(() => {
                                  try {
                                    return new URL(link.url).hostname;
                                  } catch {
                                    return link.url;
                                  }
                                })()}
                              </span>
                              {link.created_at && (
                                <>
                                  <span className="text-slate-300 select-none">•</span>
                                  <span title={`Saved at ${new Date(link.created_at).toLocaleString()}`}>
                                    Saved {new Date(link.created_at).toLocaleDateString(undefined, {
                                      month: 'short',
                                      day: 'numeric',
                                      year: 'numeric'
                                    })}
                                  </span>
                                </>
                              )}
                              {link.notes && (
                                <>
                                  <span className="text-slate-300 select-none">•</span>
                                  <span title="Has personal notes" className="inline-flex items-center gap-1 text-slate-500 font-semibold bg-indigo-50/60 px-1.5 py-0.5 rounded border border-indigo-100/40 text-[9px] select-none">
                                    <svg className="w-2.5 h-2.5 shrink-0 text-indigo-500" fill="none" stroke="currentColor" viewBox="0 0 24 24" strokeWidth="2.5">
                                      <path strokeLinecap="round" strokeLinejoin="round" d="M16.862 4.487l1.687-1.688a1.875 1.875 0 112.652 2.652L6.832 19.82a4.5 4.5 0 01-1.897 1.13l-2.685.8.8-2.685a4.5 4.5 0 011.13-1.897L16.863 4.487zm0 0L19.5 7.125" />
                                    </svg>
                                    Notes
                                  </span>
                                </>
                              )}
                              {link.updated_at && (
                                <>
                                  <span className="text-slate-300 select-none">•</span>
                                  <span title={`Edited at ${new Date(link.updated_at).toLocaleString()}`}>
                                    Edited {new Date(link.updated_at).toLocaleDateString(undefined, {
                                      month: 'short',
                                      day: 'numeric',
                                      year: 'numeric'
                                    })}
                                  </span>
                                </>
                              )}
                            </p>
                            <p className={cn(
                              "text-sm text-slate-600 leading-relaxed font-normal transition-all duration-200",
                              expandedLinkId === link.id ? "" : "line-clamp-2"
                            )}>
                              {link.description}
                            </p>
                            <div className="flex flex-wrap gap-2 mt-4">
                              {link.tags.map((tag) => (
                                <span 
                                  key={tag} 
                                  onClick={(e) => {
                                    e.stopPropagation();
                                    setSearchInputValue(tag);
                                    setSearchQuery(tag);
                                  }}
                                  className="text-[10px] font-bold bg-slate-100 hover:bg-indigo-50 text-slate-500 hover:text-indigo-600 px-2.5 py-1 rounded-md border border-slate-200/40 transition-colors"
                                >
                                  #{tag.replace(/\s+/g, '').toLowerCase()}
                                </span>
                              ))}
                            </div>
                            {expandedLinkId === link.id && link.notes && (
                              <div className="mt-4 p-4 bg-indigo-50/20 border border-indigo-100/40 rounded-xl relative" onClick={(e) => e.stopPropagation()}>
                                <div className="flex items-center gap-1.5 text-slate-500 mb-2">
                                  <svg className="w-3.5 h-3.5 shrink-0 text-indigo-500" fill="none" stroke="currentColor" viewBox="0 0 24 24" strokeWidth="2.5">
                                    <path strokeLinecap="round" strokeLinejoin="round" d="M16.862 4.487l1.687-1.688a1.875 1.875 0 112.652 2.652L6.832 19.82a4.5 4.5 0 01-1.897 1.13l-2.685.8.8-2.685a4.5 4.5 0 011.13-1.897L16.863 4.487zm0 0L19.5 7.125" />
                                  </svg>
                                  <span className="text-[10px] font-bold uppercase tracking-wider text-indigo-700/80">Personal Notes</span>
                                </div>
                                <p className="text-sm text-slate-700 font-normal whitespace-pre-wrap leading-relaxed">
                                  {link.notes}
                                </p>
                              </div>
                            )}
                          </div>
                        </div>
                        <div className="flex flex-row md:flex-col gap-3 md:gap-1.5 mt-4 md:mt-0 justify-end items-center md:items-start opacity-100 md:opacity-0 md:group-hover:opacity-100 transition-opacity border-t border-slate-100 md:border-none pt-3 md:pt-0">
                          <a 
                            href={link.url} 
                            target="_blank" 
                            rel="noopener noreferrer"
                            className="p-2 text-slate-400 hover:text-indigo-600 hover:bg-indigo-50 rounded-lg transition-colors"
                            title="Open link"
                            onClick={(e) => e.stopPropagation()}
                          >
                            <ExternalLink size={18} />
                          </a>
                          <button
                            onClick={(e) => { e.stopPropagation(); setEditingLink(link); }}
                            className="p-2 text-slate-400 hover:text-indigo-600 hover:bg-indigo-50 rounded-lg transition-colors"
                            title="Edit link details"
                          >
                            <Pencil size={18} />
                          </button>
                          <button
                            onClick={(e) => { e.stopPropagation(); handleReprocess(link); }}
                            disabled={reprocessingLinkId === link.id}
                            className="p-2 text-slate-400 hover:text-indigo-600 hover:bg-indigo-50 rounded-lg transition-colors disabled:opacity-50"
                            title="Reprocess with Gemini AI"
                          >
                            {reprocessingLinkId === link.id ? (
                              <Loader2 size={18} className="animate-spin text-indigo-600" />
                            ) : (
                              <RefreshCw size={18} />
                            )}
                          </button>
                          <button
                            onClick={(e) => { e.stopPropagation(); handleDelete(link.id); }}
                            className="p-2 text-slate-300 hover:text-rose-500 hover:bg-rose-50 rounded-lg transition-colors"
                            title="Delete link"
                          >
                            <Trash2 size={18} />
                          </button>
                        </div>
                      </div>
                    </motion.div>
                  ))}
                </AnimatePresence>

                {filteredLinks.length === 0 && (
                  <div className="text-center py-20 bg-slate-100/50 rounded-2xl border border-dashed border-slate-200 mx-1">
                    <p className="text-slate-400 text-sm font-medium italic">
                      {searchQuery ? 'No matching records found' : 'Your link vault is currently empty'}
                    </p>
                  </div>
                )}
              </div>
            </motion.div>
          )}

          {activeTab === 'explore' && (
            <motion.div
              key="explore"
              initial={{ opacity: 0, y: 10 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -10 }}
              className="mt-6 px-4 space-y-6"
            >
              {/* Stats Card */}
              <div className="grid grid-cols-2 gap-4">
                <div className="bg-white border border-slate-200 rounded-2xl p-5 shadow-xs flex flex-col justify-between">
                  <span className="text-[10px] font-black text-slate-400 uppercase tracking-widest">Saves</span>
                  <div className="mt-4 flex items-baseline gap-2">
                    <span className="text-4xl font-black text-slate-800">{links.length}</span>
                    <span className="text-slate-400 text-xs font-semibold">Total</span>
                  </div>
                </div>
                
                <div className="bg-white border border-slate-200 rounded-2xl p-5 shadow-xs flex flex-col justify-between">
                  <span className="text-[10px] font-black text-slate-400 uppercase tracking-widest">Tags</span>
                  <div className="mt-4 flex items-baseline gap-2">
                    <span className="text-4xl font-black text-slate-800">{getTagsData().length}</span>
                    <span className="text-slate-400 text-xs font-semibold">Unique</span>
                  </div>
                </div>
              </div>

              {/* Tag Cloud */}
              <div className="bg-white border border-slate-200 rounded-2xl p-5 shadow-xs">
                <h3 className="font-extrabold text-slate-800 text-sm uppercase tracking-wider mb-4 flex items-center gap-2">
                  <Activity size={16} className="text-indigo-600" />
                  Tag Frequency Cloud
                </h3>
                
                {getTagsData().length > 0 ? (
                  <div className="flex flex-wrap gap-2.5">
                    {getTagsData().map(([tag, count]) => (
                      <button
                        key={tag}
                        onClick={() => {
                          setSearchInputValue(tag);
                          setSearchQuery(tag);
                          window.location.hash = 'library';
                        }}
                        className="flex items-center gap-1.5 bg-slate-50 hover:bg-indigo-50 border border-slate-200/60 rounded-xl px-3.5 py-1.5 transition-all text-left"
                      >
                        <span className="text-xs font-bold text-slate-600 hover:text-indigo-700">#{tag}</span>
                        <span className="bg-slate-200/70 text-slate-500 text-[9px] px-1.5 py-0.5 rounded-full font-bold">
                          {count}
                        </span>
                      </button>
                    ))}
                  </div>
                ) : (
                  <p className="text-slate-400 text-xs font-medium italic text-center py-6">
                    Save links with tags to build your Explore view.
                  </p>
                )}
              </div>
            </motion.div>
          )}

          {activeTab === 'prefs' && (
            <motion.div
              key="prefs"
              initial={{ opacity: 0, y: 10 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -10 }}
              className="mt-6 px-4 space-y-6"
            >
              {/* User Profile Card */}
              <div className="bg-white border border-slate-200 rounded-2xl p-6 shadow-xs relative overflow-hidden">
                <div className="absolute right-0 top-0 w-24 h-24 bg-indigo-50 rounded-full translate-x-8 -translate-y-8 opacity-40 shrink-0" />
                <div className="flex items-center gap-4 relative z-10">
                  <div className="w-12 h-12 rounded-full bg-indigo-100 flex items-center justify-center text-indigo-600 shadow-sm shrink-0">
                    <UserIcon size={24} />
                  </div>
                  <div className="min-w-0">
                    <h3 className="font-extrabold text-slate-800 text-lg truncate leading-snug">Active Account</h3>
                    <p className="text-slate-500 text-sm truncate font-medium mt-0.5">{user.email}</p>
                  </div>
                </div>

                <div className="mt-6 pt-5 border-t border-slate-100 grid grid-cols-2 gap-4 text-xs font-semibold">
                  <div>
                    <p className="text-slate-400 uppercase tracking-widest text-[9px]">User ID</p>
                    <p className="text-slate-700 font-bold truncate mt-1">{user.uid}</p>
                  </div>
                  <div>
                    <p className="text-slate-400 uppercase tracking-widest text-[9px]">Auth Mode</p>
                    <p className="text-slate-700 font-bold mt-1">Firebase Core</p>
                  </div>
                </div>
              </div>

              {/* Offline Sync Queue Section */}
              <div className="bg-white border border-slate-200 rounded-2xl p-6 shadow-xs space-y-4">
                <h4 className="font-black text-slate-800 text-sm uppercase tracking-wider flex items-center justify-between">
                  <span className="flex items-center gap-2">
                    <Database size={18} className="text-indigo-600" />
                    Offline Sync Queue
                  </span>
                  {pendingLinks.length > 0 && (
                    <span className="bg-indigo-100 text-indigo-800 font-extrabold px-2 py-0.5 rounded text-[9px] uppercase tracking-wider">
                      {pendingLinks.length} Pending
                    </span>
                  )}
                </h4>
                
                <p className="text-slate-500 text-xs leading-relaxed font-medium">
                  When you save links without internet access, LinkVault queues them locally.
                  Once you reconnect, tap <b>Process Queue</b> below to trigger the Gemini AI title generation, summarizing, and tag generation pipeline.
                </p>

                {pendingLinks.length > 0 ? (
                  <div className="space-y-3 pt-2">
                    <button
                      onClick={processPendingLinks}
                      disabled={isProcessingPending}
                      className="w-full flex items-center justify-center gap-2 bg-indigo-600 hover:bg-indigo-700 text-white font-extrabold py-3.5 rounded-xl transition-all active:scale-[0.98] disabled:opacity-50 text-xs uppercase tracking-widest"
                    >
                      {isProcessingPending ? (
                        <>
                          <Loader2 size={16} className="animate-spin" />
                          <span>Syncing Queue...</span>
                        </>
                      ) : (
                        <span>Process Queue</span>
                      )}
                    </button>

                    <div className="space-y-2 max-h-60 overflow-y-auto pr-1">
                      {pendingLinks.map((url, i) => (
                        <div 
                          key={url + i} 
                          className="bg-slate-50 border border-slate-200/60 rounded-xl p-3 flex items-center justify-between shadow-xs"
                        >
                          <div className="min-w-0 flex-1 pr-3">
                            <p className="text-[10px] font-bold text-slate-400 uppercase tracking-wider mb-0.5">Queue ID #{i+1}</p>
                            <p className="text-xs font-semibold text-slate-700 truncate leading-relaxed">{url}</p>
                          </div>
                          <button
                            onClick={() => setPendingLinks(prev => prev.filter((_, idx) => idx !== i))}
                            className="p-1.5 text-slate-400 hover:text-rose-500 hover:bg-rose-50 rounded-lg transition-colors shrink-0"
                          >
                            <X size={16} />
                          </button>
                        </div>
                      ))}
                    </div>
                  </div>
                ) : (
                  <div className="flex items-center gap-3 bg-slate-50 border border-slate-200/60 rounded-xl p-4">
                    <CheckCircle size={20} className="text-emerald-500 shrink-0" />
                    <div>
                      <p className="text-slate-700 font-bold text-xs">Everything is Synced</p>
                      <p className="text-slate-400 text-[10px] leading-relaxed mt-0.5">
                        No links in offline queue.
                      </p>
                    </div>
                  </div>
                )}
              </div>

              {/* Cloud Sync Database Status */}
              <div className="bg-white border border-slate-200 rounded-2xl p-6 shadow-xs space-y-4">
                <h4 className="font-black text-slate-800 text-sm uppercase tracking-wider">Cloud Data Source</h4>
                
                <div className="flex items-center justify-between text-xs">
                  <div className="flex items-center gap-2 font-semibold">
                    <div className="w-2.5 h-2.5 rounded-full bg-emerald-500 animate-pulse" />
                    <span className="text-slate-600">Google Firestore Storage</span>
                  </div>
                  <span className="bg-emerald-100 text-emerald-800 font-extrabold px-2 py-0.5 rounded text-[9px] uppercase tracking-wider">Connected</span>
                </div>

                <div className="flex items-center justify-between text-xs pt-2 border-t border-slate-100">
                  <span className="text-slate-400 font-medium">Local Index Cache</span>
                  <span className="text-slate-700 font-bold uppercase tracking-wider">IndexedDB Persisted</span>
                </div>
              </div>

              {/* Google Drive Backups Section */}
              <div className="bg-white border border-slate-200 rounded-2xl p-6 shadow-xs space-y-5">
                <h4 className="font-black text-slate-800 text-sm uppercase tracking-wider flex items-center gap-2">
                  <Key size={18} className="text-indigo-600" />
                  Google Drive Pull Backups
                </h4>

                <p className="text-slate-500 text-xs leading-relaxed font-medium">
                  Automate backups directly into your personal Google Drive and Google Sheets.
                  By using a pull-based strategy, LinkVault never requests or stores your high-privilege Google credentials. 
                  Everything is processed securely within your own Google account using Google Apps Script.
                </p>

                {/* Token Generator Form */}
                <form onSubmit={handleCreateBackupToken} className="space-y-3 pt-2">
                  <div>
                    <label className="block text-[10px] font-bold text-slate-400 uppercase tracking-wider mb-1.5">
                      Token Name / Description
                    </label>
                    <div className="flex gap-2">
                      <input
                        type="text"
                        placeholder="e.g. My Sheets Backup Script"
                        value={newTokenName}
                        onChange={(e) => setNewTokenName(e.target.value)}
                        className="flex-1 bg-slate-50 border border-slate-200 rounded-xl px-4 py-3 text-xs font-semibold text-slate-700 placeholder-slate-400 focus:outline-hidden focus:ring-2 focus:ring-indigo-500/20 focus:border-indigo-500 transition-all"
                      />
                      <button
                        type="submit"
                        disabled={isCreatingBackupToken}
                        className="bg-indigo-600 hover:bg-indigo-700 text-white font-extrabold px-5 rounded-xl transition-all active:scale-[0.98] disabled:opacity-50 text-xs uppercase tracking-widest flex items-center justify-center shrink-0"
                      >
                        {isCreatingBackupToken ? (
                          <Loader2 size={16} className="animate-spin" />
                        ) : (
                          'Generate Token'
                        )}
                      </button>
                    </div>
                  </div>
                </form>

                {/* Error Banner */}
                {backupTokenError && (
                  <div className="bg-rose-50 border border-rose-100 rounded-xl p-3 text-rose-600 text-xs font-semibold">
                    {backupTokenError}
                  </div>
                )}

                {/* Display Newly Generated Token */}
                {generatedToken && (
                  <motion.div 
                    initial={{ opacity: 0, scale: 0.95 }}
                    animate={{ opacity: 1, scale: 1 }}
                    className="bg-indigo-50/50 border border-indigo-100 rounded-xl p-4 space-y-3"
                  >
                    <div>
                      <p className="text-[10px] font-bold text-indigo-700 uppercase tracking-wider mb-1">
                        Token Created: {generatedTokenName}
                      </p>
                      <p className="text-slate-500 text-[10px] leading-relaxed">
                        Copy this token now. <b>It will not be displayed again</b> for security.
                      </p>
                    </div>
                    <div className="flex gap-2">
                      <div className="flex-1 bg-slate-900 text-slate-200 font-mono text-[11px] p-3 rounded-lg select-all break-all border border-slate-800">
                        {generatedToken}
                      </div>
                      <button
                        type="button"
                        onClick={() => {
                          navigator.clipboard.writeText(generatedToken);
                          setCopiedToken(true);
                          setTimeout(() => setCopiedToken(false), 2000);
                        }}
                        className="bg-white hover:bg-slate-50 text-slate-700 border border-slate-200 font-extrabold px-3 rounded-xl transition-colors flex items-center justify-center shrink-0"
                        title="Copy token"
                      >
                        {copiedToken ? <CheckCircle size={16} className="text-emerald-500" /> : <Copy size={16} />}
                      </button>
                    </div>
                  </motion.div>
                )}

                {/* Tokens List */}
                <div className="space-y-2 pt-2">
                  <label className="block text-[10px] font-bold text-slate-400 uppercase tracking-wider">
                    Active Personal Access Tokens
                  </label>
                  
                  {isLoadingBackupTokens ? (
                    <div className="flex items-center justify-center py-4 text-slate-400 text-xs">
                      <Loader2 size={16} className="animate-spin mr-2" />
                      <span>Loading tokens...</span>
                    </div>
                  ) : (backupTokens || []).length > 0 ? (
                    <div className="space-y-2">
                      {(backupTokens || []).map((tok) => (
                        <div 
                          key={tok.id} 
                          className="bg-slate-50 border border-slate-200/60 rounded-xl p-3 flex items-center justify-between"
                        >
                          <div className="min-w-0 flex-1 pr-3">
                            <p className="text-xs font-bold text-slate-700 truncate">{tok.name}</p>
                            <p className="text-[10px] font-medium text-slate-400 mt-1">
                              Created: {new Date(tok.created_at).toLocaleDateString()} &bull; Last Used: {tok.last_used_at ? new Date(tok.last_used_at).toLocaleDateString() : 'Never'}
                            </p>
                          </div>
                          <button
                            type="button"
                            onClick={() => handleDeleteBackupToken(tok.id)}
                            className="p-1.5 text-slate-400 hover:text-rose-500 hover:bg-rose-50 rounded-lg transition-colors shrink-0"
                            title="Revoke Token"
                          >
                            <Trash2 size={16} />
                          </button>
                        </div>
                      ))}
                    </div>
                  ) : (
                    <p className="text-slate-400 text-xs font-medium italic py-2">
                      No active backup tokens. Generate one above to get started.
                    </p>
                  )}
                </div>

                {/* Setup Guide Button */}
                <div className="pt-2 border-t border-slate-100">
                  <button
                    type="button"
                    onClick={() => setShowAppsScriptGuide(!showAppsScriptGuide)}
                    className="w-full flex items-center justify-between text-left text-xs font-bold text-indigo-600 hover:text-indigo-700 py-1"
                  >
                    <span className="flex items-center gap-1.5">
                      <HelpCircle size={15} />
                      Setup Guide & Google Apps Script Code
                    </span>
                    {showAppsScriptGuide ? <ChevronUp size={16} /> : <ChevronDown size={16} />}
                  </button>

                  <AnimatePresence>
                    {showAppsScriptGuide && (
                      <motion.div
                        initial={{ opacity: 0, height: 0 }}
                        animate={{ opacity: 1, height: 'auto' }}
                        exit={{ opacity: 0, height: 0 }}
                        className="overflow-hidden space-y-4 pt-3 text-xs text-slate-600 leading-relaxed font-medium"
                      >
                        <ol className="list-decimal list-inside space-y-2 text-slate-600">
                          <li>Create a new <b>Google Sheet</b> on your personal Google Drive.</li>
                          <li>Open the sheet, go to <b>Extensions &gt; Apps Script</b> in the top menu.</li>
                          <li>Delete any existing code in the script editor and paste the template code below.</li>
                          <li>Click the <b>Project Settings</b> (gear icon) on the left sidebar.</li>
                          <li>Under <b>Script Properties</b>, add the following properties:
                            <ul className="list-disc list-inside ml-4 mt-1.5 space-y-1">
                              <li>Name: <code className="bg-slate-100 px-1.5 py-0.5 rounded text-indigo-700 font-semibold font-mono">BACKUP_TOKEN</code>, Value: <code className="text-slate-500 italic">[Your generated token from above]</code></li>
                              <li>Name: <code className="bg-slate-100 px-1.5 py-0.5 rounded text-indigo-700 font-semibold font-mono">API_URL</code>, Value: <code className="bg-slate-100 px-1.5 py-0.5 rounded text-slate-700 font-mono">{window.location.origin}/api/backup</code></li>
                            </ul>
                          </li>
                          <li>Save the script and select <code className="bg-slate-100 px-1 rounded font-semibold font-mono">runLinkVaultBackup</code> from the run menu. Click <b>Run</b>. Approve permissions when prompted.</li>
                          <li>To automate, click the <b>Triggers</b> (clock icon) on the left sidebar and set a trigger to run <code className="bg-slate-100 px-1 rounded font-semibold font-mono">runLinkVaultBackup</code> daily.</li>
                        </ol>

                        <div className="space-y-2">
                          <div className="flex items-center justify-between">
                            <span className="text-[10px] font-bold text-slate-400 uppercase tracking-wider">Apps Script Code Template</span>
                            <button
                              type="button"
                              onClick={() => {
                                navigator.clipboard.writeText(getAppsScriptTemplate(window.location.origin));
                                setCopiedScript(true);
                                setTimeout(() => setCopiedScript(false), 2000);
                              }}
                              className="text-[10px] font-bold text-indigo-600 hover:text-indigo-700 flex items-center gap-1 cursor-pointer"
                            >
                              {copiedScript ? (
                                <>
                                  <Check size={12} />
                                  Copied!
                                </>
                              ) : (
                                <>
                                  <Copy size={12} />
                                  Copy Template
                                </>
                              )}
                            </button>
                          </div>
                          <div className="bg-slate-900 text-slate-200 font-mono text-[10px] p-4 rounded-xl max-h-64 overflow-y-auto border border-slate-800 whitespace-pre-wrap select-all">
                            {getAppsScriptTemplate(window.location.origin)}
                          </div>
                        </div>
                      </motion.div>
                    )}
                  </AnimatePresence>
                </div>
              </div>

              {/* Application Updates & Cache */}
              <div className="bg-white border border-slate-200 rounded-2xl p-6 shadow-xs space-y-4">
                <div>
                  <h4 className="font-black text-slate-800 text-sm uppercase tracking-wider">Application Cache</h4>
                  <p className="text-slate-500 text-xs mt-1">
                    If the app is not updating correctly on your device, clear the cached assets to force-download the latest version.
                  </p>
                </div>
                
                <button
                  onClick={handleForceUpdate}
                  disabled={isClearingCache}
                  className="w-full flex items-center justify-center gap-2.5 bg-indigo-50 hover:bg-indigo-100/70 border border-indigo-100 text-indigo-600 font-extrabold py-3.5 rounded-xl transition-all active:scale-[0.98] disabled:opacity-50"
                >
                  {isClearingCache ? (
                    <Loader2 size={18} className="animate-spin" />
                  ) : (
                    <RefreshCw size={18} />
                  )}
                  <span className="uppercase tracking-widest text-xs">Force Update & Clear Cache</span>
                </button>

                <div className="pt-4 border-t border-slate-100 space-y-2.5 text-xs font-semibold">
                  <div className="flex justify-between items-center">
                    <span className="text-slate-400 uppercase tracking-widest text-[9px]">Git Commit</span>
                    <span className="font-mono text-slate-700 select-all">
                      {__COMMIT_HASH__}{__IS_DIRTY__ ? '*' : ''}
                    </span>
                  </div>
                  <div className="flex justify-between items-center">
                    <span className="text-slate-400 uppercase tracking-widest text-[9px]">Build Timestamp</span>
                    <span className="text-slate-700">{new Date(__BUILD_TIMESTAMP__).toLocaleString()}</span>
                  </div>
                </div>
              </div>

              {/* Actions Card */}
              <div className="bg-white border border-slate-200 rounded-2xl p-4 shadow-xs">
                <button
                  onClick={handleSignOut}
                  className="w-full flex items-center justify-center gap-2.5 bg-rose-50 hover:bg-rose-100/70 border border-rose-100 text-rose-600 font-extrabold py-3.5 rounded-xl transition-all active:scale-[0.98]"
                >
                  <LogOut size={18} />
                  <span className="uppercase tracking-widest text-xs">Sign Out of LinkVault</span>
                </button>
              </div>
            </motion.div>
          )}
        </AnimatePresence>
      </main>

      {/* Bottom Navigation */}
      <nav className="bg-white border-t border-slate-200 h-20 flex items-center justify-around px-6 fixed bottom-0 left-0 right-0 z-50 pb-[env(safe-area-inset-bottom)] shadow-[0_-4px_6px_-1px_rgba(0,0,0,0.05)]">
        <button 
          onClick={() => window.location.hash = 'library'}
          className={cn(
             "flex flex-col items-center gap-1.5 transition-transform active:scale-90",
             activeTab === 'library' ? "text-indigo-600 font-extrabold" : "text-slate-400"
          )}
        >
          <Clock size={22} strokeWidth={activeTab === 'library' ? 2.5 : 2} />
          <span className="text-[10px] font-bold uppercase tracking-wider">Library</span>
        </button>
        <button 
          onClick={() => window.location.hash = 'explore'}
          className={cn(
             "flex flex-col items-center gap-1.5 transition-transform active:scale-90",
             activeTab === 'explore' ? "text-indigo-600 font-extrabold" : "text-slate-400"
          )}
        >
          <SearchIcon size={22} strokeWidth={activeTab === 'explore' ? 2.5 : 2} />
          <span className="text-[10px] font-bold uppercase tracking-wider">Explore</span>
        </button>
        <button 
          onClick={() => window.location.hash = 'prefs'}
          className={cn(
             "flex flex-col items-center gap-1.5 transition-transform active:scale-90 relative",
             activeTab === 'prefs' ? "text-indigo-600 font-extrabold" : "text-slate-400"
          )}
        >
          <Hash size={22} strokeWidth={activeTab === 'prefs' ? 2.5 : 2} />
          {pendingLinks.length > 0 && (
            <span className="absolute -top-1 -right-1.5 w-4 h-4 bg-indigo-600 text-white rounded-full flex items-center justify-center text-[9px] font-black animate-none">
              {pendingLinks.length}
            </span>
          )}
          <span className="text-[10px] font-bold uppercase tracking-wider">Prefs</span>
        </button>
      </nav>

      {/* Add Modal */}
      <AnimatePresence>
        {isAdding && (
          <div className="fixed inset-0 z-[100] flex items-end">
            <motion.div
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              exit={{ opacity: 0 }}
              onClick={() => !isLoading && setIsAdding(false)}
              className="absolute inset-0 bg-slate-900/60 backdrop-blur-sm"
            />
            <motion.div
              initial={{ y: '100%' }}
              animate={{ y: 0 }}
              exit={{ y: '100%' }}
              transition={{ type: 'spring', damping: 30, stiffness: 400 }}
              className="relative w-full bg-white rounded-t-[32px] p-6 pb-12 shadow-2xl overflow-hidden"
            >
              <div className="w-12 h-1.5 bg-slate-200 rounded-full mx-auto mb-8 cursor-grab active:cursor-grabbing" />
              
              <div className="flex items-center justify-between mb-6">
                <div className="flex items-center gap-3">
                  <Logo size={24} />
                  <h2 className="text-xl font-extrabold text-slate-900 tracking-tight">Archive Reference</h2>
                </div>
                <button 
                  disabled={isLoading}
                  onClick={() => setIsAdding(false)}
                  className="p-2 text-slate-400 hover:bg-slate-100 rounded-full transition-colors"
                >
                  <X size={20} />
                </button>
              </div>

              <form onSubmit={handleAddLink} className="space-y-6">
                <div className="space-y-2">
                  <label htmlFor="url" className="text-[10px] font-bold text-slate-400 uppercase tracking-widest ml-1">Universal Resource Link</label>
                  <div className="relative">
                    <input
                      id="url"
                      type="url"
                      placeholder="https://..."
                      value={newUrl}
                      onChange={(e) => setNewUrl(e.target.value)}
                      required
                      autoFocus
                      className="w-full bg-slate-100 border-none rounded-xl py-4 px-4 text-base focus:ring-2 focus:ring-indigo-500 transition-all outline-none font-medium text-slate-800"
                    />
                  </div>
                </div>

                <div className="space-y-2">
                  <label htmlFor="notes" className="text-[10px] font-bold text-slate-400 uppercase tracking-widest ml-1">Personal Notes (Optional)</label>
                  <textarea
                    id="notes"
                    placeholder="Capture thoughts, quotes, or follow-ups..."
                    value={newNotes}
                    onChange={(e) => setNewNotes(e.target.value)}
                    rows={3}
                    className="w-full bg-slate-100 border-none rounded-xl py-3.5 px-4 text-base focus:ring-2 focus:ring-indigo-500 transition-all outline-none font-medium text-slate-800 resize-none placeholder:text-slate-400"
                  />
                </div>

                {error && (
                  <motion.div 
                    initial={{ opacity: 0, scale: 0.95 }}
                    animate={{ opacity: 1, scale: 1 }}
                    className="text-rose-500 text-xs font-bold bg-rose-50 p-4 rounded-xl border border-rose-100 flex items-start gap-3"
                  >
                    <div className="w-5 h-5 rounded-full bg-rose-100 flex items-center justify-center shrink-0">!</div>
                    {error}
                  </motion.div>
                )}

                <button
                  type="submit"
                  disabled={isLoading}
                  className="w-full bg-indigo-600 text-white font-bold py-4 rounded-xl flex items-center justify-center gap-3 disabled:bg-slate-300 disabled:cursor-not-allowed transition-all shadow-lg shadow-indigo-100 active:scale-[0.97]"
                >
                  {isLoading ? (
                    <>
                      <Loader2 className="animate-spin" size={20} />
                      <span className="uppercase tracking-widest text-xs">AI SYNTHESIZING...</span>
                    </>
                  ) : (
                    <span className="uppercase tracking-widest text-xs">ARCHIVE NOW</span>
                  )}
                </button>
              </form>
            </motion.div>
          </div>
        )}
      </AnimatePresence>

      {/* Edit Link Modal */}
      <AnimatePresence>
        {editingLink && (
          <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/40 backdrop-blur-xs">
            <motion.div
              initial={{ opacity: 0, scale: 0.95 }}
              animate={{ opacity: 1, scale: 1 }}
              exit={{ opacity: 0, scale: 0.95 }}
              className="w-full max-w-md bg-white rounded-2xl border border-slate-200 shadow-xl overflow-hidden"
            >
              <div className="flex items-center justify-between px-6 py-4 border-b border-slate-100">
                <h3 className="font-semibold text-slate-800 text-lg">Edit Link Details</h3>
                <button
                  onClick={() => setEditingLink(null)}
                  className="p-1.5 text-slate-400 hover:text-slate-600 hover:bg-slate-50 rounded-lg transition-colors"
                >
                  <X size={18} />
                </button>
              </div>
              
              <form onSubmit={handleUpdateLink} className="p-6 space-y-4">
                {editError && (
                  <div className="p-3 text-xs text-rose-600 bg-rose-50 border border-rose-100 rounded-lg">
                    {editError}
                  </div>
                )}
                
                <div className="space-y-1.5">
                  <label className="text-[10px] font-bold text-slate-400 uppercase tracking-wider block">
                    Title
                  </label>
                  <input
                    type="text"
                    value={editTitle}
                    onChange={(e) => setEditTitle(e.target.value)}
                    required
                    className="w-full px-3.5 py-2.5 bg-slate-50 border border-slate-200 rounded-xl text-slate-700 placeholder-slate-400 focus:outline-hidden focus:ring-2 focus:ring-indigo-500/20 focus:border-indigo-500 font-normal transition-all text-sm"
                    placeholder="e.g. Awesome Project Page"
                  />
                </div>

                <div className="space-y-1.5">
                  <label className="text-[10px] font-bold text-slate-400 uppercase tracking-wider block">
                    Description
                  </label>
                  <textarea
                    value={editDescription}
                    onChange={(e) => setEditDescription(e.target.value)}
                    rows={3}
                    className="w-full px-3.5 py-2.5 bg-slate-50 border border-slate-200 rounded-xl text-slate-700 placeholder-slate-400 focus:outline-hidden focus:ring-2 focus:ring-indigo-500/20 focus:border-indigo-500 font-normal transition-all text-sm resize-none"
                    placeholder="Enter description..."
                  />
                </div>

                <div className="space-y-1.5">
                  <label className="text-[10px] font-bold text-slate-400 uppercase tracking-wider block">
                    Tags (comma-separated)
                  </label>
                  <input
                    type="text"
                    value={editTags}
                    onChange={(e) => setEditTags(e.target.value)}
                    className="w-full px-3.5 py-2.5 bg-slate-50 border border-slate-200 rounded-xl text-slate-700 placeholder-slate-400 focus:outline-hidden focus:ring-2 focus:ring-indigo-500/20 focus:border-indigo-500 font-normal transition-all text-sm"
                    placeholder="e.g. tech, coding, design"
                  />
                </div>

                <div className="space-y-1.5">
                  <label className="text-[10px] font-bold text-slate-400 uppercase tracking-wider block">
                    Personal Notes (Optional)
                  </label>
                  <textarea
                    value={editNotes}
                    onChange={(e) => setEditNotes(e.target.value)}
                    rows={4}
                    className="w-full px-3.5 py-2.5 bg-slate-50 border border-slate-200 rounded-xl text-slate-700 placeholder-slate-400 focus:outline-hidden focus:ring-2 focus:ring-indigo-500/20 focus:border-indigo-500 font-normal transition-all text-sm resize-none"
                    placeholder="Capture thoughts, quotes, or follow-ups..."
                  />
                </div>

                <div className="flex gap-3 justify-end pt-2">
                  <button
                    type="button"
                    onClick={() => setEditingLink(null)}
                    className="px-4 py-2 border border-slate-200 text-slate-600 text-xs font-semibold rounded-xl hover:bg-slate-50 transition-colors"
                  >
                    Cancel
                  </button>
                  <button
                    type="submit"
                    disabled={isSavingEdit}
                    className="px-4 py-2 bg-indigo-600 hover:bg-indigo-700 text-white text-xs font-semibold rounded-xl shadow-xs transition-colors flex items-center gap-1.5 disabled:opacity-50"
                  >
                    {isSavingEdit ? (
                      <>
                        <Loader2 size={14} className="animate-spin" />
                        Saving...
                      </>
                    ) : (
                      'Save Changes'
                    )}
                  </button>
                </div>
              </form>
            </motion.div>
          </div>
        )}
      </AnimatePresence>
    </div>
  );
}
