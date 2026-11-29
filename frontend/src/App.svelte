<script>
  import { onMount, tick } from 'svelte';
  import { fade } from 'svelte/transition';
  import { EventsOn } from '../wailsjs/runtime/runtime.js';
  import * as AppActions from '../wailsjs/go/main/App.js';
  import { writable } from 'svelte/store';
  import { Icons } from './Icons.js'; 
  import logo from './assets/images/logo.png';
  
  // Components
  import Toasts from './components/Toasts.svelte';
  import Auth from './components/Auth.svelte';
  import Sidebar from './components/Sidebar.svelte';
  import Chat from './components/Chat.svelte';
  import Settings from './components/Settings.svelte';
  import Modals from './components/Modals.svelte';
  import QRModal from './components/QRModal.svelte';
  
  import { showToast } from './stores.js';
  import { getInitials, formatTime, parseMarkdown, getStatusColor, getStatusText } from './utils.js';

  // --- Global State ---
  let screen = 'login'; // login | main
  let identity = null;
  let isLoading = false;
  let isSending = false;
  let networkStatus = 'offline';
  let myDestination = '';
  let currentUserInfo = null;
  let unreadCount = 0;
  
  // Sidebar/Contacts State
  let contacts = [];
  let searchQuery = '';
  let sidebarWidth = 300;
  let isInitializing = false;
  let selectedContact = null;
  let isResizing = false;
  let activeFolderId = 'all';
  let folders = [];
  let showAddContact = false;
  let addContactName = '';
  let addContactAddress = '';
  let pinnedChats = [];
  
  // Chat State
  let messages = [];
  let newMessage = '';
  let selectedFiles = [];
  let filePreviews = {};
  let editingMessageId = null;
  let editMessageContent = '';
  let isCompressed = true;
  let previewImage = null;
  let previewImagePath = '';
  let previewZoom = 1;
  let replyingTo = null;
  let canLoadMore = true;
  let isLoadingMore = false;
  
  // Settings State
  let showSettings = false;
  let settingsView = 'menu';
  let activeSettingsTab = 'profile';
  let profileNickname = '';
  let profileBio = '';
  let profileAvatar = '';
  let routerSettings = { tunnelLength: 1, logToFile: false };
  let selectedProfile = null;
  let showQRModal = false;

  // Modals State
  let showConfirmModal = false;
  let confirmModalTitle = '';
  let confirmModalText = '';
  let confirmAction = null;
  
  let showSeedModal = false;
  let showChangePinModal = false;
  
  let showFolderModal = false;
  let isEditingFolder = false;
  let currentFolderData = { ID: '', Name: '', Icon: '📁' };
  
  let aboutInfo = { app_version: '', i2p_version: '', i2p_path: '', author: '', license: '' };
  
  let showContactProfile = false;
  
  // Context Menus
  let contextMenu = { show: false, x: 0, y: 0, contact: null };
  let messageContextMenu = { show: false, x: 0, y: 0, message: null };
  
    let showFolderAddList = false;

    let forwardModalMsg = null;
    let globalActiveCallBanner = null;
    if (typeof window !== 'undefined') {
        window.addEventListener('hydra-call-banner', () => {
            globalActiveCallBanner = window.__hydraActiveCall || null;
        });
    }

    async function executeForwardMessage(targetContact) {
        if (!forwardModalMsg || !targetContact) return;
        const isChanOrGrp = String(targetContact.Nickname || '').startsWith('👥') || String(targetContact.Nickname || '').startsWith('📢');
        if (isChanOrGrp && localStorage.getItem('hydra_group_admins_only_' + targetContact.ID) === '1') {
            showToast('⛔ В этой группе/канале запрещена отправка сообщений участникам', 'error');
            return;
        }
        const rawText = forwardModalMsg.Content || '';
        const payload = rawText.startsWith('[HYDRA_') ? rawText : ('↪️ Переслано:\n' + rawText);
        try {
            await AppActions.SendText(targetContact.ID, payload, '');
            showToast('✅ Переслано в «' + targetContact.Nickname + '»', 'success');
        } catch (e) {
            showToast('Ошибка пересылки: ' + e, 'error');
        }
        forwardModalMsg = null;
    }
    
    let showFolderRemList = false;

    if (typeof window !== 'undefined') {
                window.__onHydraCallNotifAction = async (senderNick, action) => {
            if (typeof window.__onHydraChatCallAction === 'function') {
                window.__onHydraChatCallAction(senderNick, action);
                return;
            }
            const list = (contacts && contacts.length > 0) ? contacts : (await AppActions.GetContacts().catch(() => []));
            const target = (list || []).find(c => (c.Nickname || '').toLowerCase().includes((senderNick || '').toLowerCase()));
            if (target) {
                window.__pendingHydraCallAction = { senderNick, action, ts: Date.now() };
                selectContact(target);
            }
        };

        window.__onHydraDirectReply = async (senderNick, replyText) => {
            // Фиксируем ответ из уведомления: на 1 час показываем точное время онлайна, затем снова 24ч
            localStorage.setItem('hydra_direct_reply_ts', String(Date.now()));
            localStorage.setItem('hydra_last_unlock_ts', String(Date.now()));
            const list = await AppActions.GetContacts().catch(() => []);
            const target = (list || []).find(c => (c.Nickname || '').toLowerCase().includes((senderNick || '').toLowerCase()));
            if (target) {
                await AppActions.SendText(target.ID, replyText, '');
                loadContacts();
            }
        };
    }
    
  let folderContextMenu = { show: false, x: 0, y: 0, folder: null };

  // Mobile View
  const mobileView = writable('list'); // 'list', 'chat', 'settings', 'search'
  let isMobile = true;

  
    // Фиксация реальной высоты экрана для Android 7-15 (исключает скачки и растягивание)
    if (typeof window !== 'undefined' && !window.__hydraHeightSync) {
        window.__hydraHeightSync = true;
        const syncAppHeight = () => {
            const h = (window.visualViewport && window.visualViewport.height) ? window.visualViewport.height : window.innerHeight;
            document.documentElement.style.setProperty('--app-height', Math.round(h) + 'px');
        };
        syncAppHeight();
        window.addEventListener('resize', syncAppHeight);
        if (window.visualViewport) {
            window.visualViewport.addEventListener('resize', syncAppHeight);
        }
    }
    
  function updateIsMobile() {
      isMobile = true; // Android-only
  }

  
    // Перехват системных alert от http://127.0.0.1 и показ красивого тоста
    if (typeof window !== 'undefined' && !window.__hydraAlertPatched) {
        window.__hydraAlertPatched = true;
        window.alert = (msg) => {
            const text = String(msg || '').replace(/^Error:\s*/i, '');
            if (typeof showToast === 'function') {
                showToast(text, text.includes('✅') ? 'success' : 'error');
            }
        };
        // Автоматический запрос ПИН-кода / отпечатка при каждом сворачивании приложения
        document.addEventListener('visibilitychange', () => {
            if (document.visibilityState === 'hidden') {
                const mustLock = localStorage.getItem('hydra_always_lock') !== '0';
                // Блокировка управляется 30-секундным таймером
            }
        });
    }

    
    if (typeof window !== 'undefined') {
        window.__lockHydraNow = () => {
            if (window.__hydraSkipLock) return;
            if (screen === 'main') {
                window.__savedViewBeforeLock = $mobileView;
                window.__savedSettingsBeforeLock = showSettings;
                screen = 'login';
                if (window.__setHydraBlur) window.__setHydraBlur(true);
                if (window.__addHydraLog) window.__addHydraLog('SECURITY-LOCK', '🔒 Приложение свёрнуто — включён экран блокировки и матовый фильтр!');
            }
        };
    }
    
    onMount(async () => {
    updateIsMobile();
    window.addEventListener('resize', updateIsMobile);
    
    // Focus tracking
    window.addEventListener('focus', () => AppActions.SetAppFocus(true));
    window.addEventListener('blur', () => AppActions.SetAppFocus(false));
    AppActions.SetAppFocus(document.hasFocus());
    
    // Load pinned chats
    try {
        const savedPinned = localStorage.getItem('pinnedChats');
        if (savedPinned) pinnedChats = JSON.parse(savedPinned);
    } catch (e) { console.error('Error loading pinned chats:', e); }

    // Check if already logged in (Point 8)
    try {
        const myInfo = await AppActions.GetMyInfo();
        if (myInfo && myInfo.ID) {
            console.log("[App] Found existing session, skipping login to:", myInfo.Nickname);
            await loadMyInfo();
            screen = 'main';
            if (typeof window !== 'undefined' && window.__setHydraBlur) window.__setHydraBlur(false);
            loadContacts();
        }
    } catch (e) { console.log("[App] No active session on startup"); }

    // Back button support for mobile
    window.addEventListener('popstate', (e) => {
        if (isMobile) {
            if (showSettings) {
                showSettings = false;
                if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              mobileView.set('list');
          }
          }
            } else if (selectedContact) {
                selectContact(null);
                if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              mobileView.set('list');
          }
          }
            }
        }
    });
    
    // Listen for events (move before any awaits!)
    EventsOn("network_status", (status) => {
        console.log("[App] Network status changed:", status);
        networkStatus = status;
    });
    
    EventsOn("new_message", (msg) => {
        if (!msg) return;
        // Более надежная проверка на принадлежность сообщения текущему чату
        const isCurrentChat = selectedContact && (
            msg.ChatID === selectedContact.ChatID || 
            msg.chat_id === selectedContact.ChatID ||
            msg.ChatID === selectedContact.ID ||
            msg.SenderID === selectedContact.PublicKey ||
            msg.sender_id === selectedContact.PublicKey ||
            (msg.sender_addr && msg.sender_addr === selectedContact.I2PAddress) ||
            (msg.IsOutgoing && (msg.ChatID === selectedContact.ChatID || msg.chat_id === selectedContact.ChatID))
        );

        if (isCurrentChat) {
            // Check if optimistic message exists and replace it
            const existingIdx = (messages || []).findIndex(m => m.ID === msg.ID || (m._optimistic && m.Content === msg.Content && m.Timestamp >= msg.Timestamp - 5000));
            if (existingIdx !== -1) {
                const updated = [...messages];
                updated[existingIdx] = msg;
                messages = updated;
            } else {
                // Remove optimistic messages that match (by tempId prefix)
                messages = [...(messages || []).filter(m => !m._optimistic), msg];
            }
            // scrollToBottom();
        }
        if (!msg.IsOutgoing && window.HydraNative?.playIncomingSound) window.HydraNative.playIncomingSound('message');
        loadContacts(); // Update last message
    });

    EventsOn("new_contact", (data) => {
        if (data && data.nickname) {
            showToast(`Новый контакт: ${data.nickname}`, 'success', 5000);
        }
        loadContacts();
    });

    EventsOn("contact_updated", async () => {
        console.log("[App] Received contact_updated event, reloading contacts...");
        await loadContacts();

        // Check if selectedContact needs update
        if (selectedContact) {
            const updated = contacts.find(c => c.ID === selectedContact.ID);
            if (updated) {
                // Critical: Check if ChatID changed
                if (updated.ChatID !== selectedContact.ChatID) {
                    console.log("[App] Selected contact updated (ChatID changed), reloading chat from", selectedContact.ChatID, "to", updated.ChatID);
                    // Update local reference immediately so new_message can match it while loadMessages is pending
                    selectedContact = updated;
                    await loadMessages(updated.ID);
                } else if (
                    updated.Nickname !== selectedContact.Nickname ||
                    updated.Avatar !== selectedContact.Avatar ||
                    updated.IsBlocked !== selectedContact.IsBlocked ||
                    updated.IsVerified !== selectedContact.IsVerified
                ) {
                    // Only update reference if visible fields changed
                    console.log("[App] Selected contact updated (Info changed), updating reference...");
                    selectedContact = updated;
                } else {
                    // Data is same, DO NOT touch selectedContact to avoid re-render
                }
            }
        }
    });

        EventsOn("hydra_call_signal", (sig) => {
        if (sig && sig.content && String(sig.content).startsWith('[HYDRA_CALL_RING]:')) {
            window.__lastIncomingCallOffer = { ...sig, ts: Date.now() };
        } else if (sig && sig.content && (String(sig.content).startsWith('[HYDRA_CALL_END]:') || String(sig.content).startsWith('[HYDRA_CALL_MISSED]:'))) {
            window.__lastIncomingCallOffer = null;
        }
    });

    EventsOn("unread_count", (count) => {
        unreadCount = count;
    });

    // Check network status AFTER listeners are ready
    try {
        const initialStatus = await AppActions.GetNetworkStatus();
        console.log("[App] Initial network status:", initialStatus);
        networkStatus = initialStatus;
    } catch (e) {
        console.error("[App] Failed to get network status:", e);
    }
  });

  async function loadMyInfo() {
      const info = await AppActions.GetMyInfo();
      if (info) {
          currentUserInfo = info;
          profileNickname = info.Nickname;
          profileAvatar = info.Avatar;
          myDestination = info.PublicKey || info.Destination;
          identity = info.ID;
          if (info.Status) networkStatus = info.Status;
      }
      // Load current profile metadata for PIN settings
      try {
          selectedProfile = await AppActions.GetCurrentProfile();
      } catch(e) { console.warn('GetCurrentProfile failed:', e); }

      // Load unread count
      try {
          unreadCount = await AppActions.GetUnreadCount();
      } catch(e) { console.warn('GetUnreadCount failed:', e); }
  }

  let isLoaderRunning = false;
  async function loadContacts() {
      if (isLoaderRunning) return;
      isLoaderRunning = true;
      try {
          const result = await AppActions.GetContacts();
          contacts = result || [];
          await loadFolders();
      } catch (err) {
          console.error("[App] loadContacts failed:", err);
      } finally {
          isLoaderRunning = false;
      }
  }

  async function loadFolders() {
      console.log("[App] loadFolders started");
      try {
          const f = await AppActions.GetFolders();
          console.log("[App] loadFolders: folders received:", f?.length || 0);
          folders = f || [];
      } catch (err) {
          console.error("[App] loadFolders failed:", err);
      }
  }

  async function onLoginSuccess() {
      if (isInitializing) return;
      isInitializing = true;
      try {
          await loadMyInfo();
          screen = 'main';
            if (typeof window !== 'undefined' && window.__setHydraBlur) window.__setHydraBlur(false);
          networkStatus = await AppActions.GetNetworkStatus();
          if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              mobileView.set('list');
          }
          }
          
          // Wait for essential data before hiding the overlay
          await loadContacts();
          loadAboutInfo();
          
          // Start background polling
          setInterval(loadContacts, 300 * 1000);
          setInterval(async () => {
              const status = await AppActions.GetNetworkStatus();
              if (status !== networkStatus) {
                  console.log("[App] Polled network status changed:", status);
                  networkStatus = status;
              }
          }, 60 * 1000); // Check status every 60s
      } catch (err) {
          console.error("[App] onLoginSuccess failed:", err);
          showToast("Ошибка при загрузке данных: " + err, 'error');
          screen = 'main';
            if (typeof window !== 'undefined' && window.__setHydraBlur) window.__setHydraBlur(false);
      } finally {
          isInitializing = false;
      }
  }

  async function handleLogout() {
      console.log("[App] Logging out, resetting all states...");
      await AppActions.Logout();
      screen = 'login';
      identity = null;
      selectedContact = null;
      showSettings = false;
      contacts = [];
      folders = [];
      activeFolderId = 'all';
      searchQuery = '';
      currentUserInfo = null;
  }

  function selectContact(contact) {
      if (!contact) {
          selectedContact = null;
          messages = [];
          AppActions.SetActiveChat("");
          return;
      }
      if (contact.IsFavorites || contact.Nickname === 'Избранное') {
          contact.ID = identity || 'favorites_self';
          contact.ChatID = identity || 'favorites_self';
          contact.IsFavorites = true;
      }
      selectedContact = contact;
      showSettings = false;
      showContactProfile = false;
      loadMessages(contact.ID);
      
      AppActions.SetActiveChat(contact.ChatID || "");
      
      // Update unread count immediately
      contact.UnreadCount = 0;
      contacts = [...contacts];
      if (contact.ChatID) {
          AppActions.MarkChatAsRead(contact.ChatID);
      }
      if (isMobile) {
          mobileView.set('chat');
          // Add history state for back button
          window.history.pushState({view: 'chat'}, '');
      }
  }

  let isChatLoading = false;

  async function loadMessages(contactId) {
      isChatLoading = true;
      try {
          const contact = contacts.find(c => c.ID === contactId);
          if (contact && contact.ChatID) {
              await AppActions.MarkChatAsRead(contact.ChatID).catch(() => {});
          }
      } catch (e) {}
      
      try {
          canLoadMore = true;
          const limit = 200;
          messages = await AppActions.GetMessages(contactId, limit, 0);
          if (messages && messages.length < limit) {
              canLoadMore = false;
          }
      } catch (err) {
          messages = [];
          canLoadMore = false;
      } finally {
          isChatLoading = false;
      }
      // scrollToBottom removed as it belongs to Chat component
  }

  async function loadMoreMessages() {
      if (!selectedContact || !canLoadMore || isLoadingMore) return;
      
      isLoadingMore = true;
      try {
          const limit = 200;
          const offset = messages.length;
          const moreMessages = await AppActions.GetMessages(selectedContact.ID, limit, offset);
          
          if (!moreMessages || moreMessages.length < limit) {
              canLoadMore = false;
          }
          
          if (moreMessages && moreMessages.length > 0) {
              messages = [...moreMessages, ...messages];
          }
      } catch (err) {
          console.error('[App] Failed to load more messages:', err);
      } finally {
          isLoadingMore = false;
      }
  }

  async function jumpToMessage(msgId) {
      if (!selectedContact) return;
      
      // Check if already in messages
      const found = messages.find(m => m.ID === msgId);
      if (found) {
          await tick();
          const target = document.getElementById(`msg-${msgId}`);
          if (target) {
              target.scrollIntoView({ behavior: 'smooth', block: 'center' });
              target.classList.add('highlight-scroll');
              setTimeout(() => target.classList.remove('highlight-scroll'), 2000);
          }
          return;
      }

      if (!canLoadMore) return;

      // Search deeper
      let currentOffset = messages.length;
      const limit = 500; // Load larger batches for jumping
      let searchCount = 0;
      
      showToast("Поиск сообщения в истории...", "info");
      
      while (canLoadMore && searchCount < 5) { // Max 2500 extra messages
          const batch = await AppActions.GetMessages(selectedContact.ID, limit, currentOffset);
          if (!batch || batch.length === 0) {
              canLoadMore = false;
              break;
          }
          
          messages = [...batch, ...messages];
          currentOffset += batch.length;
          if (batch.length < limit) canLoadMore = false;
          
          const inBatch = batch.find(m => m.ID === msgId);
          if (inBatch) {
              await tick();
              const target = document.getElementById(`msg-${msgId}`);
              if (target) {
                  target.scrollIntoView({ behavior: 'smooth', block: 'center' });
                  target.classList.add('highlight-scroll');
                  setTimeout(() => target.classList.remove('highlight-scroll'), 2000);
              }
              return;
          }
          searchCount++;
      }
      
      showToast("Сообщение не найдено в ближайшей истории", "error");
  }

  async function sendMessage() {
      if (!selectedContact || (!newMessage.trim() && selectedFiles.length === 0)) return;
      if (isSending) return;
      
      // Client-side length check
      if (newMessage.length > 4096) {
          showToast(`Сообщение слишком длинное (${newMessage.length}/4096)`, 'error');
          return;
      }
      
      isSending = true;
      const text = newMessage;
      const files = [...selectedFiles];
      const compress = isCompressed;
      
      // Optimistic UI — мгновенно показываем сообщение
      const tempId = '_opt_' + Date.now().toString();
      const optimisticMsg = {
          ID: tempId,
          Content: text,
          Timestamp: Date.now(),
          IsOutgoing: true,
          Status: 'sending',
          ContentType: files.length > 0 ? 'mixed' : 'text',
          ReplyToID: replyingTo?.ID,
          ReplyPreview: replyingTo ? { 
              AuthorName: (replyingTo.SenderID === identity ? 'Я' : (selectedContact.Nickname?.length > 50 ? selectedContact.Nickname.substring(0, 47) + '...' : selectedContact.Nickname)), 
              Content: (replyingTo.Content || "").length > 100 ? replyingTo.Content.substring(0, 97) + '...' : (replyingTo.Content || (replyingTo.ContentType === 'mixed' ? '📷 Фото' : '📎 Файл'))
          } : null,
          _optimistic: true
      };
      
      const replyID = replyingTo?.ID || "";
      replyingTo = null; // Clear immediately after getting ID
      
      messages = [...(messages || []), optimisticMsg];
      scrollToBottom();
      
      // Очищаем инпут мгновенно
      newMessage = '';
      selectedFiles = [];
      filePreviews = {};
      
      try {
          if (files.length > 0) {
              await AppActions.SendFileMessage(selectedContact.ID, text, replyID, files, !compress);
          } else {
              await AppActions.SendText(selectedContact.ID, text, replyID);
          }
          // Убираем оптимистичное сообщение (реальное придёт через событие)
          messages = (messages || []).filter(m => m.ID !== tempId);
          // Removed redundant loadMessages to prevent UI reset loop
          // await loadMessages(selectedContact.ID);
      } catch (err) {
          showToast(err, 'error');
          // Помечаем как ошибку
          messages = (messages || []).map(m => m.ID === tempId ? {...m, Status: 'failed', _optimistic: false} : m);
      } finally {
          isSending = false;
      }
  }

  function scrollToBottom() {
      tick().then(() => {
          const container = document.querySelector('.messages-container');
          if (container) container.scrollTop = container.scrollHeight;
      });
  }

  // --- Handlers for Components ---
  const sidebarHandlers = {
      onSelectContact: selectContact,
      onContextMenu: (e, contact) => {
          contextMenu = { show: true, x: e.clientX || (e.touches ? e.touches[0].clientX : 0), y: e.clientY || (e.touches ? e.touches[0].clientY : 0), contact };
      },
      onToggleSettings: () => { 
          if (showSettings) {
              showSettings = false;
              if (isMobile) if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              mobileView.set('list');
          }
          }
          } else {
              showSettings = true;
              settingsView = 'menu';
              if (isMobile) {
                  mobileView.set('settings');
                  window.history.pushState({view: 'settings'}, '');
              }
          }
      },
      onStartResize: (e) => {
          isResizing = true;
          const handleMove = (e) => {
              if (!isResizing) return;
              let newWidth = e.clientX - 72;
              if (newWidth >= 240 && newWidth <= 600) sidebarWidth = newWidth;
          };
          const handleUp = () => {
              isResizing = false;
              window.removeEventListener('mousemove', handleMove);
              window.removeEventListener('mouseup', handleUp);
          };
          window.addEventListener('mousemove', handleMove);
          window.addEventListener('mouseup', handleUp);
      },
      onOpenAddContact: () => { 
          showAddContact = true;
          addContactName = '';
          addContactAddress = '';
      },
      onAddContactFromClipboard: async () => {
          try {
              const newContact = await AppActions.AddContactFromClipboard();
              
              // Optimistic update
              if (newContact) {
                  contacts = [newContact, ...contacts];
              }
              
              loadContacts();
              showToast("Контакт добавлен", "success");
          } catch (e) { showToast(e, "error"); }
      },
      onCopyDestination: () => {
          AppActions.ClipboardSet(myDestination);
          showToast("Адрес скопирован", "success");
      },
      onOpenMyQR: () => { showQRModal = true; },
      onSelectFolder: (id) => { activeFolderId = id; showSettings = false; },
      onEditFolder: (folder) => {
          isEditingFolder = true;
          currentFolderData = { 
              ID: folder.ID || folder.id, 
              Name: folder.Name || folder.name, 
              Icon: folder.Icon || folder.icon 
          };
          showFolderModal = true;
      },
      onCreateFolder: () => {
          isEditingFolder = false;
          currentFolderData = { ID: '', Name: '', Icon: '📁' };
          showFolderModal = true;
      },
      onFolderContextMenu: (e, folder) => {
          folderContextMenu = { show: true, x: e.clientX, y: e.clientY, folder: folder };
      },
      onTogglePin: (contactId) => {
          if (pinnedChats.includes(contactId)) {
              pinnedChats = pinnedChats.filter(id => id !== contactId);
          } else {
              if (pinnedChats.length >= 5) {
                  showToast('Максимум 5 закрепленных чатов', 'error');
                  return;
              }
              pinnedChats = [...pinnedChats, contactId];
          }
          localStorage.setItem('pinnedChats', JSON.stringify(pinnedChats));
      },
      onMovePin: (contactId, direction) => {
          if (!pinnedChats.includes(contactId)) {
              pinnedChats = [...pinnedChats, ...contacts.map(c => c.ID).filter(id => !pinnedChats.includes(id))];
          }
          const index = pinnedChats.indexOf(contactId);
          if (index === -1) return;
          const newIndex = index + direction;
          if (newIndex < 0 || newIndex >= pinnedChats.length) return;
          const temp = pinnedChats[index];
          pinnedChats[index] = pinnedChats[newIndex];
          pinnedChats[newIndex] = temp;
          pinnedChats = [...pinnedChats];
          localStorage.setItem('pinnedChats', JSON.stringify(pinnedChats));
          contacts = [...contacts];
      }
  };

  const chatHandlers = {
      onSendMessage: sendMessage,
      onKeyPress: (e) => {
          if (e.key === 'Enter' && !e.shiftKey) {
              e.preventDefault();
              sendMessage();
          }
      },
      onPaste: async (e) => {
          const items = (e.clipboardData || e.originalEvent?.clipboardData)?.items;
          if (!items) return;
          for (let i = 0; i < items.length; i++) {
              const item = items[i];
              if (item.kind === 'file' && item.type.indexOf('image/') !== -1) {
                  e.preventDefault();
                  const blob = item.getAsFile();
                  const reader = new FileReader();
                  reader.onload = async (event) => {
                      try {
                          const base64 = event.target.result;
                          const path = await AppActions.SaveTempImage(base64, 'pasted_image.png');
                          if (selectedFiles.length < 6) {
                              selectedFiles = [...selectedFiles, path];
                              const previewB64 = base64.split(',')[1];
                              filePreviews[path] = previewB64;
                              filePreviews = filePreviews;
                          } else {
                              showToast('Максимум 6 вложений', 'error');
                          }
                      } catch (err) {
                          console.error('Paste error', err);
                          showToast('Ошибка вставки изображения', 'error');
                      }
                  };
                  reader.readAsDataURL(blob);
                  return;
              }
          }
      },
      onSelectFiles: async () => {
          const files = await AppActions.SelectFiles();
          if (files) {
              selectedFiles = [...selectedFiles, ...files];
              for (const f of files) {
                  try {
                      const thumb = await AppActions.GetImageThumbnail(f);
                      if (thumb) filePreviews[f] = thumb;
                  } catch(e) {}
              }
          }
      },
      onRemoveFile: (i) => {
          selectedFiles.splice(i, 1);
          selectedFiles = [...selectedFiles];
      },
      onShowMessageMenu: (e, msg) => {
          let x = e.clientX || (e.touches ? e.touches[0].clientX : 0);
          let y = e.clientY || (e.touches ? e.touches[0].clientY : 0);
          // Prevent overflow
          const menuWidth = 200;
          const menuHeight = 180;
          if (x + menuWidth > window.innerWidth) x = window.innerWidth - menuWidth - 10;
          if (y + menuHeight > window.innerHeight) y = window.innerHeight - menuHeight - 10;
          messageContextMenu = { show: true, x, y, message: msg };
      },
      onAcceptTransfer: async (msg) => {
          await AppActions.AcceptFileTransfer(msg.ID);
          showToast("Передача начата", "info");
      },
      onDeclineTransfer: async (msg) => {
          await AppActions.DeclineFileTransfer(msg.ID);
      },
      onOpenContactProfile: () => { showContactProfile = true; },
      onSaveEditMessage: async () => {
          await AppActions.EditMessage(editingMessageId, editMessageContent);
          editingMessageId = null;
          loadMessages(selectedContact.ID);
      },
      onCancelEdit: () => { editingMessageId = null; },
      onOpenFile: (path) => AppActions.OpenFile(path),
      onSaveFile: async (path, filename) => {
          try {
              await AppActions.SaveFileToLocation(path, filename);
              showToast("Файл сохранен", "success");
          } catch (e) {
              if (e) showToast(e, "error");
          }
      },
      onPreviewImage: async (path) => {
          previewImagePath = path;
          previewZoom = 1;
          const base64 = await AppActions.GetFileBase64(path);
          previewImage = "data:image/jpeg;base64," + base64;
      },
      startLoadingImage: (node, path) => {
          console.log('[App] Requesting thumbnail for:', path);
          AppActions.GetImageThumbnail(path).then(base64 => {
              if (base64) {
                  node.src = "data:image/png;base64," + base64;
                  node.onload = () => node.dispatchEvent(new CustomEvent('load'));
              }
          }).catch(e => {
              console.error('[App] Failed to load thumbnail:', e);
          });
      },
      onCancelReply: () => { replyingTo = null; }
  };

  const settingsHandlers = {
      onSaveProfile: async () => {
          await AppActions.UpdateMyProfile(profileNickname, profileBio, profileAvatar);
          await loadMyInfo(); // Refresh state
          showToast("Профиль сохранен", "success");
      },
      onSaveRouterSettings: async () => {
          await AppActions.SaveRouterSettings(routerSettings);
          showToast("Настройки сохранены. Требуется перезапуск.", "info");
      },
      onAvatarChange: async () => {
          try {
              const file = await AppActions.SelectImage();
              if (file) {
                  const thumb = await AppActions.GetImageThumbnail(file);
                  if (thumb) {
                      profileAvatar = "data:image/png;base64," + thumb;
                      showToast("Аватар выбран. Нажмите 'Сохранить', чтобы применить.", "info");
                  }
              }
          } catch (e) {
              showToast("Ошибка выбора файла: " + e, "error");
          }
      },
      onLogout: handleLogout,
      onTogglePinUsage: async () => {
          if (!selectedProfile) return;
          try {
              const newUsePin = !selectedProfile.use_pin;
              if (newUsePin) {
                  // Включаем PIN — нужен новый PIN
                  const pin = prompt('Введите новый ПИН-код (минимум 6 символов):');
                  if (!pin || pin.length < 6) { showToast('ПИН-код должен быть минимум 6 символов', 'error'); return; }
                  const mnemonic = currentUserInfo?.Mnemonic || '';
                  await AppActions.UpdateProfile(selectedProfile.id, '', '', false, true, pin, mnemonic);
              } else {
                  // Отключаем PIN
                  const mnemonic = currentUserInfo?.Mnemonic || '';
                  await AppActions.UpdateProfile(selectedProfile.id, '', '', false, false, '', mnemonic);
              }
              selectedProfile = await AppActions.GetCurrentProfile();
              showToast(newUsePin ? 'ПИН-код включён' : 'ПИН-код отключён', 'success');
          } catch(e) { showToast('Ошибка: ' + e, 'error'); }
      },
      onChangePin: async () => {
          if (!selectedProfile) return;
          showChangePinModal = true;
      },
      onBackToMenu: () => { settingsView = 'menu'; },
      onOpenCategory: (id) => { 
          activeSettingsTab = id; 
          settingsView = 'details'; 
          if (id === 'about') loadAboutInfo();
      },
      onClose: () => { 
          showSettings = false; 
          if (isMobile) if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              mobileView.set('list');
          }
          }
      },
      onUpdateProfile: async (addr) => {
          try {
              if (AppActions.RequestProfile) {
                  await AppActions.RequestProfile(addr);
              } else if (AppActions.RequestProfileUpdate) {
                  // Fallback for older binary if exists
                  await AppActions.RequestProfileUpdate(addr);
              } else {
                  console.warn("RequestProfile not found in AppActions");
              }
              showToast('Запрос обновления профиля отправлен', 'info');
          } catch(e) {
              console.error(e);
              showToast('Ошибка обновления профиля', 'error');
          }
      },
      onShowSeed: () => { showSeedModal = true; },
      onCheckUpdates: async () => {
          const res = await AppActions.CheckForUpdates();
          showToast(res, 'success');
      }
  };

  async function loadAboutInfo() {
      try {
          aboutInfo = await AppActions.GetAppAboutInfo();
      } catch (e) {
          console.error("Failed to load about info", e);
      }
  }

  const modalHandlers = {
      onConfirm: () => { confirmAction(); showConfirmModal = false; },
      onCancelConfirm: () => { showConfirmModal = false; },
      onSaveFolder: async () => {
          const rawName = (currentFolderData.Name || '').trim();
          if (!isEditingFolder && (rawName.startsWith('👥 ') || rawName.startsWith('📢 '))) {
              const isChan = rawName.startsWith('📢 ');
              const roomSeed = btoa(unescape(encodeURIComponent('HYDRA_ROOM_' + rawName + '_' + Date.now()))).replace(/=/g, '') + '00000000000000000000000000000000';
              const roomKey = roomSeed.slice(0, 43) + '=';
              try {
                  await AppActions.AddContact(rawName, roomKey);
                  showFolderModal = false;
                  await loadContacts();
                  showToast(isChan ? '📢 Канал создан в списке чатов!' : '👥 Группа создана в списке чатов!', 'success');
                  return;
              } catch (e) {
                  showToast('Ошибка создания комнаты: ' + e, 'error');
              }
          }
          if (isEditingFolder) {
              await AppActions.UpdateFolder(currentFolderData.ID, currentFolderData.Name, currentFolderData.Icon);
          } else {
              await AppActions.CreateFolder(currentFolderData.Name, currentFolderData.Icon);
          }
          showFolderModal = false;
          loadContacts();
      },
      onDeleteFolder: async () => {
          const folder = folderContextMenu.folder || (isEditingFolder ? currentFolderData : null);
          const folderID = folder?.ID || folder?.id;
          if (!folderID) return;
          
          showConfirmModal = true;
          confirmModalTitle = "Удалить папку";
          confirmModalText = `Вы уверены, что хотите удалить папку "${folder.Name || folder.name}"? Сами чаты останутся в общем списке.`;
          confirmAction = async () => {
              await AppActions.DeleteFolder(folderID);
              showFolderModal = false;
              folderContextMenu.show = false;
              loadContacts();
              showToast("Папка удалена", "success");
          };
      },
      onCancelFolder: () => { showFolderModal = false; },
      onCloseContactProfile: () => { showContactProfile = false; },
      onAddContact: async () => {
          console.log("Adding contact:", { name: addContactName, address: addContactAddress });
          const trimmedName = addContactName?.trim();
          const trimmedAddress = addContactAddress?.trim();

          if (!trimmedName || !trimmedAddress) {
              showToast("Заполните все поля", "error");
              return;
          }
          try {
              const newContact = await AppActions.AddContact(trimmedName, trimmedAddress);
              showAddContact = false;
              addContactName = '';
              addContactAddress = '';
              
              // Optimistic update: add to list immediately
              if (newContact) {
                  contacts = [newContact, ...contacts];
              }
              
              // Then reload to get full info (last messages etc)
              loadContacts();
              showToast("Контакт добавлен", "success");
          } catch (e) { 
              console.error("Failed to add contact:", e);
              showToast(e, "error"); 
          }
      },
      onCancelAddContact: () => { 
          showAddContact = false;
          addContactName = '';
          addContactAddress = '';
      },
      onCloseSeed: () => { showSeedModal = false; },
      onSavePin: async (pin) => {
          if (!selectedProfile) return;
          try {
              const mnemonic = currentUserInfo?.Mnemonic || '';
              await AppActions.UpdateProfile(selectedProfile.id, '', '', false, true, pin, mnemonic);
              selectedProfile = await AppActions.GetCurrentProfile();
              showChangePinModal = false;
              showToast('ПИН-код обновлён', 'success');
          } catch(e) { 
              showToast('Ошибка: ' + e, 'error'); 
          }
      },
      onCancelChangePin: () => { showChangePinModal = false; }
  };
</script>

<svelte:window 
    on:click={() => { contextMenu.show = false; messageContextMenu.show = false; folderContextMenu.show = false; }} 
    on:keydown={(e) => {
        if (e.key === 'Escape') {
            messageContextMenu.show = false;
            contextMenu.show = false;
            folderContextMenu.show = false;
            if (editingMessageId) { editingMessageId = null; editMessageContent = ''; }
            if (previewImage) { previewImage = null; }
            if (showSettings && isMobile) { showSettings = false; if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              mobileView.set('list');
          }
          } }
            if (showAddContact) { showAddContact = false; }
            if (showContactProfile) { showContactProfile = false; }
        }
    }}
/>

<main>
    <Toasts />

    {#if globalActiveCallBanner && $mobileView !== 'chat'}
        <div on:click={() => { if (globalActiveCallBanner?.contact) selectContact(globalActiveCallBanner.contact); }} style="position: fixed; top: env(safe-area-inset-top, 0px); left: 0; right: 0; z-index: 99998; background: linear-gradient(90deg, #10B981, #059669); color: #fff; padding: 10px 16px; display: flex; justify-content: space-between; align-items: center; font-size: 13px; font-weight: 800; box-shadow: 0 4px 16px rgba(0,0,0,0.45); cursor: pointer;">
            <span>📞 Идёт звонок: {globalActiveCallBanner.nick || 'Hydra'}</span>
            <span>Вернуться ›</span>
        </div>
    {/if}

    {#if forwardModalMsg}
        <div on:click={() => forwardModalMsg = null} style="position: fixed; top: 0; right: 0; bottom: 0; left: 0; background: rgba(8,9,14,0.88); z-index: 99999; display: flex; align-items: center; justify-content: center; padding: 16px;">
            <div on:click|stopPropagation style="background: #1A1C20; border: 1px solid rgba(59,130,246,0.35); border-radius: 24px; padding: 18px; width: 100%; max-width: 360px; max-height: 75vh; display: flex; flex-direction: column;">
                <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 12px;">
                    <h3 style="margin: 0; font-size: 16px; color: #fff;">↪️ Переслать в...</h3>
                    <button type="button" on:click={() => forwardModalMsg = null} style="background: #28292D; color: #fff; border: none; border-radius: 50%; width: 32px; height: 32px;">✕</button>
                </div>
                <div style="overflow-y: auto; display: flex; flex-direction: column; gap: 8px;">
                    {#each contacts as c}
                        <button type="button" on:click={() => executeForwardMessage(c)} style="display: flex; align-items: center; justify-content: space-between; padding: 10px 14px; background: #121316; border: 1px solid rgba(255,255,255,0.06); border-radius: 14px; color: #E5E7EB; font-weight: 700; font-size: 14px; text-align: left; cursor: pointer;">
                            <span style="overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">{c.Nickname}</span>
                            <span style="color: #60A5FA; font-size: 12px;">➤</span>
                        </button>
                    {/each}
                </div>
            </div>
        </div>
    {/if}


    {#if isInitializing}
        <div class="initializing-overlay animate-fade-in">
            <div class="glass-panel" style="padding: 40px; border-radius: 24px; text-align: center; border: 1px solid rgba(255,255,255,0.1); background: rgba(30,30,46,0.8); backdrop-filter: blur(20px);">
                <div class="spinner-xl"></div>
                <h2 style="margin-top: 24px; color: #fff; font-weight: 600;">Подключение...</h2>
                <p style="color: var(--text-secondary); margin-top: 8px;">Синхронизация профиля и контактов</p>
            </div>
        </div>
    {/if}

    {#if screen === 'login'}
        <Auth {logo} {onLoginSuccess} />
    {:else}
        <div class="main-screen" class:mobile-layout={isMobile}>
            {#if isMobile}
                {#if $mobileView === 'list'}
                    <Sidebar 
                        {isMobile} {contacts} {folders} {activeFolderId} {searchQuery} 
                        {networkStatus} {showSettings} {sidebarWidth} {isResizing} {selectedContact}
                        {unreadCount} {identity} {pinnedChats}
                        {...sidebarHandlers} 
                    />
                {:else if $mobileView === 'chat' && selectedContact}
                    <div class="content-area">
                        <Chat 
                            isLoading={isChatLoading}
                            {selectedContact} {messages} bind:newMessage bind:selectedFiles {filePreviews}
                            {editingMessageId} {editMessageContent} bind:isCompressed {previewImage}
                            bind:replyingTo {isMobile}
                            {canLoadMore} onLoadMore={loadMoreMessages}
                            onJumpToMessage={(e) => jumpToMessage(e.detail)}
                            onBack={() => { selectContact(null); if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              if (window.__savedViewBeforeLock) {
              showSettings = !!window.__savedSettingsBeforeLock;
              mobileView.set(window.__savedViewBeforeLock);
              window.__savedViewBeforeLock = null;
          } else if (!selectedContact && !showSettings) {
              mobileView.set('list');
          }
          } }}
                            on:refresh={() => loadMessages(selectedContact?.ID)}
                            {...chatHandlers}
                        />
                    </div>
                {:else if $mobileView === 'settings'}
                     <div class="content-area">
                        <Settings 
                            bind:profileNickname={profileNickname} bind:profileBio={profileBio} bind:profileAvatar={profileAvatar} {routerSettings} 
                            settingsCategories={[
                                {id: 'profile', name: 'Профиль', icon: Icons.User},
                                {id: 'privacy', name: 'Приватность', icon: Icons.Lock},
                                {id: 'network', name: 'Сеть', icon: Icons.Globe},
                                {id: 'about', name: 'О программе', icon: Icons.Info}
                            ]}
                            {activeSettingsTab} {settingsView} {selectedProfile} {networkStatus} {myDestination}
                            {aboutInfo}
                            {...settingsHandlers} 
                        />
                     </div>
                {:else}
                    <div class="content-area">
                        <div class="no-chat">
                            <div class="ghost-logo-wrapper">
                                <div class="icon-svg-xl">{@html Icons.Ghost}</div>
                            </div>
                            <h2>Hydra</h2>
                            <p>Выберите чат для начала общения</p>
                        </div>
                    </div>
                {/if}
            {:else}
                <Sidebar 
                    {isMobile} {contacts} {folders} {activeFolderId} {searchQuery} 
                    {networkStatus} {showSettings} {sidebarWidth} {isResizing} {selectedContact}
                    {unreadCount} {identity} {pinnedChats}
                    {...sidebarHandlers} 
                />
                
                <div class="content-area">
                    {#if showSettings}
                        <Settings 
                            bind:profileNickname={profileNickname} 
                            bind:profileBio={profileBio} 
                            bind:profileAvatar={profileAvatar} 
                            {routerSettings} 
                            settingsCategories={[
                                {id: 'profile', name: 'Профиль', icon: Icons.User},
                                {id: 'privacy', name: 'Приватность', icon: Icons.Lock},
                                {id: 'network', name: 'Сеть', icon: Icons.Globe},
                                {id: 'about', name: 'О программе', icon: Icons.Info}
                            ]}
                            {activeSettingsTab} {settingsView} {selectedProfile} {networkStatus} {myDestination}
                            {aboutInfo}
                            {...settingsHandlers} 
                        />
                    {:else if selectedContact}
                        <Chat 
                            isLoading={isChatLoading}
                            {selectedContact} {messages} bind:newMessage bind:selectedFiles {filePreviews}
                            {editingMessageId} {editMessageContent} bind:isCompressed {previewImage}
                            bind:replyingTo isMobile={false}
                            {canLoadMore} onLoadMore={loadMoreMessages}
                            onJumpToMessage={(e) => jumpToMessage(e.detail)}
                            {...chatHandlers}
                        />
                    {:else}
                        <div class="no-chat animate-fade-in">
                            <div class="ghost-logo-wrapper">
                                <div class="icon-svg-xl">{@html Icons.Ghost}</div>
                            </div>
                            <h2>Hydra</h2>
                            <p>Выберите чат для начала общения</p>
                        </div>
                    {/if}
                </div>
            {/if}
        </div>
    {/if}

    <Modals
        {showConfirmModal} {confirmModalTitle} {confirmModalText} 
        onConfirm={modalHandlers.onConfirm} 
        onCancelConfirm={modalHandlers.onCancelConfirm}
        {showFolderModal} {isEditingFolder} 
        bind:folderName={currentFolderData.Name} 
        bind:folderIcon={currentFolderData.Icon}
        onSaveFolder={modalHandlers.onSaveFolder}
        onCancelFolder={modalHandlers.onCancelFolder}
        onDeleteFolder={modalHandlers.onDeleteFolder}
        showContactProfile={showContactProfile} 
        contact={selectedContact}
        messages={messages}
        onPreviewImage={chatHandlers.onPreviewImage}
        onSaveFile={chatHandlers.onSaveFile} 
        onCloseContactProfile={modalHandlers.onCloseContactProfile} 
        onUpdateProfile={settingsHandlers.onUpdateProfile}
        {showAddContact} 
        onAddContact={modalHandlers.onAddContact} 
        onCancelAddContact={modalHandlers.onCancelAddContact} 
        bind:addContactName 
        bind:addContactAddress
        {showSeedModal} 
        mnemonic={currentUserInfo?.Mnemonic || ''} 
        onCloseSeed={modalHandlers.onCloseSeed}
        {showChangePinModal} 
        onSavePin={modalHandlers.onSavePin} 
        onCancelChangePin={modalHandlers.onCancelChangePin}
    />

    <QRModal 
        show={showQRModal} 
        address={myDestination} 
        on:close={() => showQRModal = false} 
        on:toast={(e) => showToast(e.detail.message, e.detail.type)}
    />

    {#if previewImage}
        <div class="fullscreen-preview" on:click={() => previewImage = null}>
            <img src={previewImage} alt="Preview" />
        </div>
    {/if}

    {#if contextMenu.show}
        <div class="menu-backdrop" on:click={() => contextMenu.show = false} on:touchmove|preventDefault></div>
        <div class="context-menu" style="top: 50%; left: 50%; transform: translate(-50%, -50%); width: 260px; max-width: 88vw;">
            {#if folders.length > 0}
                {@const inFolders = folders.filter(f => (f.ChatIDs || f.chat_ids || []).includes(contextMenu.contact.ID))}
                {@const notInFolders = folders.filter(f => !(f.ChatIDs || f.chat_ids || []).includes(contextMenu.contact.ID))}

                {#if notInFolders.length > 0}
                    <div class="context-item" style="color: #60A5FA; font-weight: 700;" on:click|stopPropagation={() => showFolderAddList = !showFolderAddList}>
                        📁 Добавить в папку {showFolderAddList ? '▾' : '▸'}
                    </div>
                    {#if showFolderAddList}
                        {#each notInFolders as folder}
                            <div class="context-item" style="padding-left: 28px; background: rgba(29,78,216,0.12);" on:click|stopPropagation={async () => {
                                await AppActions.AddChatToFolder(folder.ID || folder.id, contextMenu.contact.ID);
                                await loadFolders();
                                showFolderAddList = false;
                                contextMenu.show = false;
                                showToast(`Добавлено в папку "${folder.Name || folder.name}"`, 'success');
                            }}>{folder.Icon || folder.icon} {folder.Name || folder.name}</div>
                        {/each}
                    {/if}
                {/if}

                {#if inFolders.length > 0}
                    <div class="context-item" style="color: #FCA5A5;" on:click|stopPropagation={() => showFolderRemList = !showFolderRemList}>
                        📁 Убрать из папки {showFolderRemList ? '▾' : '▸'}
                    </div>
                    {#if showFolderRemList}
                        {#each inFolders as folder}
                            <div class="context-item" style="padding-left: 28px;" on:click|stopPropagation={async () => {
                                await AppActions.RemoveChatFromFolder(folder.ID || folder.id, contextMenu.contact.ID);
                                await loadFolders();
                                showFolderRemList = false;
                                contextMenu.show = false;
                                showToast(`Убрано из папки "${folder.Name || folder.name}"`, 'info');
                            }}>{folder.Icon || folder.icon} {folder.Name || folder.name}</div>
                        {/each}
                    {/if}
                {/if}
            {/if}
            <div class="context-item" on:click={() => {
                sidebarHandlers.onTogglePin(contextMenu.contact.ID);
                contextMenu.show = false;
            }}>
                📌 {pinnedChats.includes(contextMenu.contact.ID) ? 'Открепить' : 'Закрепить'}
            </div>
            <div class="context-item" on:click={() => {
                sidebarHandlers.onMovePin(contextMenu.contact.ID, -1);
                contextMenu.show = false;
            }}>⬆️ Переместить выше</div>
            <div class="context-item" on:click={() => {
                sidebarHandlers.onMovePin(contextMenu.contact.ID, 1);
                contextMenu.show = false;
            }}>⬇️ Переместить ниже</div>
            <div class="context-item danger" on:click={() => {
                const target = contextMenu.contact;
                contextMenu.show = false;
                if (target && window.__openDeleteChatConfirmModal) {
                    window.__openDeleteChatConfirmModal(target);
                }
            }}>Удалить диалог</div>
        </div>
    {/if}

    {#if folderContextMenu.show}
        <div class="menu-backdrop" on:click={() => folderContextMenu.show = false} on:touchmove|preventDefault></div>
        <div class="context-menu" style="top: 50%; left: 50%; transform: translate(-50%, -50%); width: 240px; max-width: 88vw;">
            <div class="context-item" on:click={() => { 
                sidebarHandlers.onEditFolder(folderContextMenu.folder);
                folderContextMenu.show = false;
            }}>Редактировать</div>
            <div class="context-item danger" on:click={() => {
                modalHandlers.onDeleteFolder();
            }}>Удалить папку</div>
        </div>
    {/if}

    {#if messageContextMenu.show}
        <div class="menu-backdrop" on:click={() => messageContextMenu.show = false} on:touchmove|preventDefault></div>
        <div class="context-menu" style="top: 50%; left: 50%; transform: translate(-50%, -50%); width: 265px; max-width: 90vw; border-radius: 22px; padding: 10px;">
            <div class="context-item" on:click={() => {
                replyingTo = messageContextMenu.message;
                messageContextMenu.show = false;
                // Focus textarea
                setTimeout(() => {
                    const ta = document.querySelector('.message-input');
                    if (ta) ta.focus();
                }, 100);
            }}>Ответить</div>
            <div class="context-item" on:click={() => {
                forwardModalMsg = messageContextMenu.message;
                messageContextMenu.show = false;
            }}>↪️ Переслать</div>
            {#if messageContextMenu.message?.Content && !messageContextMenu.message.Content.startsWith('[HYDRA_')}
                <div class="context-item" on:click={() => {
                    AppActions.ClipboardSet(messageContextMenu.message.Content);
                    showToast('Текст скопирован', 'success');
                    messageContextMenu.show = false;
                }}>Копировать текст</div>
            {/if}
            {#if messageContextMenu.message?.Content && !messageContextMenu.message.Content.startsWith('[HYDRA_')}
                <div class="context-item" on:click={() => {
                    if (window.__openHydraQuoteModal) window.__openHydraQuoteModal(messageContextMenu.message);
                    messageContextMenu.show = false;
                }}>✂️ Выделить / цитировать отрывок</div>
            {/if}
            <div class="context-item" on:click={() => {
                if (window.__toggleHydraSelectMode) window.__toggleHydraSelectMode(messageContextMenu.message);
                messageContextMenu.show = false;
            }}>☑️ Выбрать несколько</div>
            {#if messageContextMenu.message?.IsOutgoing}
                <div class="context-item" on:click={() => {
                    editingMessageId = messageContextMenu.message.ID;
                    editMessageContent = messageContextMenu.message.Content;
                    messageContextMenu.show = false;
                }}>Редактировать</div>
            {/if}
            <div class="context-item danger" on:click={() => {
                AppActions.DeleteMessage(messageContextMenu.message.ID);
                loadMessages(selectedContact.ID);
                messageContextMenu.show = false;
            }}>🗑️ Удалить у меня</div>
            <div class="context-item danger" style="font-weight: 700;" on:click={async () => {
                const mId = messageContextMenu.message.ID;
                messageContextMenu.show = false;
                await AppActions.DeleteMessage(mId);
                if (selectedContact && !selectedContact.IsFavorites) {
                    await AppActions.SendText(selectedContact.ID, '[HYDRA_DEL_MSG]:' + mId, '').catch(() => {});
                }
                loadMessages(selectedContact.ID);
            }}>🔥 Удалить у всех</div>
        </div>
    {/if}
</main>

<style>
    :global(:root) {
        --bg-primary: #121316;
        --bg-secondary: #1A1C20;
        --bg-tertiary: #141619;
        --bg-input: #121316;
        --text-primary: #ffffff;
        --text-secondary: #a0a0ba;
        --accent: #1D4ED8;
        --border: rgba(255,255,255,0.05);
    }

    
    :global(html), :global(body) {
        height: var(--app-height, 100vh) !important;
        max-height: var(--app-height, 100vh) !important;
        overflow: hidden !important;
        overscroll-behavior: none !important;
        position: fixed !important;
        top: 0; right: 0; bottom: 0; left: 0;
        width: 100% !important;
    }
    main {
        height: var(--app-height, 100vh) !important;
        max-height: var(--app-height, 100vh) !important;
        overflow: hidden !important;
    }
    
    :global(body) {
        margin: 0;
        background: var(--bg-primary);
        color: var(--text-primary);
        font-family: 'Inter', -apple-system, sans-serif;
    }

    .main-screen { display: flex; height: var(--app-height, 100vh); overflow: hidden; }
    .content-area { flex: 1; display: flex; flex-direction: column; position: relative; }
    
    .no-chat { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 16px; opacity: 0.7; }

    .context-menu {
        position: fixed; background: var(--bg-secondary); border: 1px solid var(--border); border-radius: 8px; padding: 4px; z-index: 10000; box-shadow: 0 10px 30px rgba(0,0,0,0.5);
    }
    .menu-backdrop {
        position: fixed; top: 0; right: 0; bottom: 0; left: 0; z-index: 9999; background: rgba(0,0,0,0.1);
    }
    .context-item { padding: 10px 16px; cursor: pointer; border-radius: 4px; font-size: 14px; position: relative; }
    .context-item:hover { background: rgba(255,255,255,0.1); }
    .context-item.danger { color: #ff6b6b; }

    .submenu-parent {
        position: relative;
    }
    .submenu-parent:hover .context-submenu {
        display: block;
    }
    .context-submenu {
        display: none;
        position: absolute;
        left: 100%;
        top: 0;
        background: var(--bg-secondary);
        border: 1px solid var(--border);
        border-radius: 8px;
        padding: 4px;
        min-width: 150px;
        box-shadow: 0 10px 30px rgba(0,0,0,0.5);
        margin-left: 4px;
    }

    .btn-danger {
        background: #ff4757;
        color: white;
        border: none;
    }
    .btn-danger:hover {
        background: #ff6b81;
        transform: translateY(-1px);
        box-shadow: 0 4px 12px rgba(255, 71, 87, 0.3);
    }

    .fullscreen-preview {
        position: fixed; top: 0; right: 0; bottom: 0; left: 0; background: rgba(0,0,0,0.9); z-index: 20000; display: flex; align-items: center; justify-content: center;
    }
    .fullscreen-preview img { max-width: 90%; max-height: 90%; object-fit: contain; }

    .ghost-logo-wrapper {
        width: 120px;
        height: 120px;
        background: linear-gradient(135deg, rgba(29, 78, 216, 0.1), rgba(59, 130, 246, 0.1));
        border-radius: 35px;
        display: flex;
        align-items: center;
        justify-content: center;
        color: var(--accent);
        opacity: 0.8;
        margin-bottom: 20px;
        border: 1px solid rgba(29, 78, 216, 0.1);
    }
    .icon-svg-xl { width: 64px; height: 64px; }
    .icon-svg-xl :global(svg) { width: 100%; height: 100%; }

    .initializing-overlay {
        position: fixed; top: 0; right: 0; bottom: 0; left: 0; background: var(--bg-primary); z-index: 15000;
        display: flex; align-items: center; justify-content: center;
    }
    .spinner-xl {
        width: 60px; height: 60px; border: 5px solid rgba(255,255,255,0.1);
        border-top-color: var(--accent); border-radius: 50%;
        animation: spin 1s linear infinite; margin: 0 auto;
    }
    @keyframes spin { to { transform: rotate(360deg); } }

    @keyframes fadeIn { from { opacity: 0; } to { opacity: 1; } }
    .animate-fade-in { animation: fadeIn 0.4s ease-out forwards; }
    
    @keyframes slideDown { from { opacity: 0; transform: translateY(-10px); } to { opacity: 1; transform: translateY(0); } }
    .animate-slide-down { animation: slideDown 0.3s ease-out forwards; }

    @keyframes messageSlide { from { opacity: 0; transform: translateY(10px); } to { opacity: 1; transform: translateY(0); } }
    .animate-message { animation: messageSlide 0.2s ease-out forwards; }

    /* Mobile layout specific fixes */
    .mobile-layout .sidebar { width: 100% !important; border-right: none; }
    .mobile-layout .content-area { width: 100%; height: 100%; }



    :global(:root) {
        --bg-primary: #121316 !important;
        --bg-secondary: #1A1C20 !important;
        --bg-tertiary: #22252A !important;
        --bg-input: #141619 !important;
        --accent: #1D4ED8 !important;
        --text-primary: #E5E7EB !important;
        --text-secondary: #9CA3AF !important;
        --border: rgba(59, 130, 246, 0.14) !important;
    }
    :global(body), :global(.app-container), :global(.login-screen), :global(.content-area) {
        background: #121316 !important;
        color: #E5E7EB !important;
    }
    :global(.sidebar), :global(.glass-panel), :global(.settings-card), :global(.modal-content) {
        background: #1A1C20 !important;
        border: 1px solid rgba(59, 130, 246, 0.14) !important;
        border-radius: 24px !important;
    }
    :global(.btn-primary), :global(.btn-primary-premium) {
        background: linear-gradient(135deg, #1E3A8A, #1D4ED8) !important;
        color: #FFFFFF !important;
        border: 1px solid rgba(96, 165, 250, 0.3) !important;
        border-radius: 100px !important;
        font-weight: 700 !important;
    }
    :global(.message.outgoing .message-bubble:not(.circle-only-bubble)) {
        background: linear-gradient(135deg, #172554, #1E3A8A) !important;
        border: 1px solid rgba(59, 130, 246, 0.25) !important;
        color: #F3F4F6 !important;
    }
    

    :global(.settings-content-area), :global(.contacts-list), :global(.messages-container) {
        overflow-y: auto !important;
        -webkit-overflow-scrolling: touch !important;
        touch-action: pan-y !important;
        overscroll-behavior-y: contain !important;
    }
    :global(.chat-avatar), :global(.contact-avatar) {
        flex-shrink: 0 !important;
        min-width: 42px !important;
        min-height: 42px !important;
        aspect-ratio: 1 / 1 !important;
    }
    
</style>
