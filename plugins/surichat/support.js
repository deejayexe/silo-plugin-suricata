"use strict";

const el = id => document.getElementById(id);
const base = new URL(location.href);
base.pathname = base.pathname.replace(/\/support\/?$/, "/");
base.search = "";
base.hash = "";

const translations = {
  "Volver": "Back",
  "El acceso a tus bibliotecas está pausado. Escribe aquí para contactar con un administrador de Silo.": "Your library access is paused. Write here to contact a Silo administrator.",
  "Chat privado de soporte para usuarios de Silo.": "Private support chat for Silo users.",
  "Usuario": "User",
  "Iniciar conversación": "Start a conversation",
  "Cargando usuarios…": "Loading users…",
  "Selecciona un usuario": "Choose a user",
  "No hay usuarios activos.": "No active users.",
  "Reintentar": "Retry",
  "Idioma": "Language",
  "Conversaciones": "Conversations",
  "Administrador de Silo": "Silo administrator",
  "Abriendo la conversación…": "Opening the conversation…",
  "Ver mensajes anteriores": "View older messages",
  "Historial": "Message history",
  "Mensaje": "Message",
  "Escribe un mensaje…": "Write a message…",
  "Enviar": "Send",
  "Marcar como leído": "Mark as read",
  "Acciones del mensaje": "Message actions",
  "Responder": "Reply",
  "Respondiendo a": "Replying to",
  "Cancelar respuesta": "Cancel reply",
  "Eliminar": "Delete",
  "¿Eliminar este mensaje para los dos?": "Delete this message for both sides?",
  "Mensaje eliminado": "Message deleted",
  "No se pudo eliminar el mensaje.": "Could not delete the message.",
  "El mensaje citado ya no está disponible.": "The quoted message is no longer available.",
  "Todavía no hay mensajes.": "No messages yet.",
  "Selecciona una conversación o un usuario.": "Choose a conversation or a user.",
  "Vuelve a abrir Surichat desde tu sesión de Silo.": "Reopen Surichat from your Silo session.",
  "No se pudo conectar con Surichat.": "Could not connect to Surichat.",
  "No se pudo completar la solicitud.": "Could not complete the request.",
  "Acceso reservado a administración.": "Administrator access required.",
  "Ruta desconocida.": "Unknown route.",
  "No se pudo abrir el historial. Comprueba la ruta y los permisos de SQLite.": "Could not open the history. Check the SQLite path and permissions.",
  "Solo puedes ver tu conversación.": "You can only view your own conversation.",
  "Solo puedes escribir en tu conversación.": "You can only post to your own conversation.",
  "Se esperaba una solicitud JSON.": "Expected a JSON request.",
  "Solicitud inválida.": "Invalid request.",
  "La sesión del chat cambió. Vuelve a cargar Surichat.": "Your chat session changed. Reload Surichat.",
  "Escribe entre 1 y 2000 caracteres.": "Enter between 1 and 2000 characters.",
  "Selecciona un usuario.": "Select a user.",
  "No se pudo verificar la cuenta de Silo.": "Could not verify the Silo account.",
  "No se pudo acceder al historial.": "Could not access the history.",
  "Configura la URL interna y la clave de Silo para iniciar chats.": "Configure the internal Silo URL and API key to start chats.",
  "No se pudo consultar las cuentas del servidor.": "Could not look up accounts on the server.",
  "Avisar durante la reproducción": "Notify active players",
  "Aviso de reproducción": "Playback notice",
  "Cerrar": "Close",
  "Mensaje en pantalla": "On-screen message",
  "Actualizar sesiones": "Refresh sessions",
  "Enviar aviso": "Send notice",
  "Consultando sesiones…": "Looking up sessions…",
  "No hay sesiones en reproducción que admitan avisos.": "No playing sessions support notices.",
  "Configura las claves de lectura y de avisos de reproducción.": "Configure the read and playback notice API keys.",
  "Revisa el permiso admin:sessions:control de la clave de avisos.": "Check the notice API key's admin:sessions:control scope.",
  "Revisa el permiso admin:monitor:read de la clave de lectura.": "Check the read API key's admin:monitor:read scope.",
  "No se pudo consultar la reproducción en Silo.": "Could not look up playback sessions in Silo.",
  "Esta instalación de Silo no ofrece avisos de reproducción.": "This Silo installation does not offer playback notices.",
  "No se pudo preparar el aviso de reproducción.": "Could not prepare the playback notice.",
  "Usuario de Silo": "Silo user",
  "Enviado": "Sent",
  "Leído": "Read",
};

const libraryNoticeText = "El acceso a tus bibliotecas está pausado. Escribe aquí para contactar con un administrador de Silo.";
let viewer = "";
let language = "es";
let date;
let accounts = [];
let renderedAccounts = "";
let unread = 0;
let chatUnread = 0;
let recipientReadThrough = 0;
let status = "Abriendo la conversación…";
let directoryStatus = "";
let directoryUsers = [];
let directoryToken = "";
let marking = false;
const tr = value => language === "en" && Object.hasOwn(translations, value) ? translations[value] : value;
const languageKey = () => "silo-support.language." + base.pathname + viewer;

function setStatus(value) {
  status = value;
  el("status").textContent = tr(status);
}

function renderUnread() {
  el("unread").hidden = unread === 0;
  const text = unreadLabel(unread);
  if (el("unread").textContent !== text) el("unread").textContent = text;
  el("read").hidden = !chatUnread || messages.length === 0;
}

function renderLanguage() {
  document.documentElement.lang = language;
  document.title = "Surichat · Silo";
  el("language").value = language;
  for (const [selector, label] of Object.entries({
    "#library-notice": libraryNoticeText,
    "#back": "Volver", "#intro": "Chat privado de soporte para usuarios de Silo.", "label[for=language]": "Idioma", "#panel h2": "Conversaciones",
    "label[for=directory]": "Iniciar conversación", "#retry-directory": "Reintentar",
    "#older": "Ver mensajes anteriores",
    "label[for=message]": "Mensaje", "#read": "Marcar como leído", "#cancel-reply": "Cancelar respuesta",
    "#reply-action span": "Responder", "#delete-action span": "Eliminar",
    "#open-playback-notice": "Avisar durante la reproducción", "#playback-title": "Aviso de reproducción",
    "#close-playback-notice": "Cerrar", "#playback-message-label": "Mensaje en pantalla",
    "#refresh-playback-sessions": "Actualizar sesiones", "#send-playback-notice": "Enviar aviso",
  })) document.querySelector(selector).textContent = tr(label);
  el("send").setAttribute("aria-label", tr("Enviar"));
  el("send").title = tr("Enviar");
  el("message-menu").setAttribute("aria-label", tr("Acciones del mensaje"));
  el("message").placeholder = tr("Escribe un mensaje…");
  el("messages").setAttribute("aria-label", tr("Historial"));
  renderTitle();
  renderDirectory();
  date = new Intl.DateTimeFormat(language, { dateStyle: "short", timeStyle: "short" });
  setStatus(status);
  renderAccounts(accounts);
  render("preserve");
}

async function request(route, options = {}) {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 12000);
  try {
    return await readResponse(await fetch(new URL(route, base), {
      ...options,
      cache: "no-store",
      redirect: "error",
      signal: controller.signal,
    }), route);
  } catch (error) {
    if (controller.signal.aborted) throw new Error("No se pudo conectar con Surichat.");
    throw error;
  } finally {
    clearTimeout(timeout);
  }
}

async function readResponse(response, route) {
  const json = response.headers.get("content-type")?.includes("json");
  if (response.status === 401 || (response.status === 403 && (route.startsWith("state?") || !json))) {
    const error = new Error("Vuelve a abrir Surichat desde tu sesión de Silo.");
    error.sessionExpired = true;
    throw error;
  }
  if (!json) {
    throw new Error("No se pudo conectar con Surichat.");
  }
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || "No se pudo completar la solicitud.");
  return data;
}

let selected = null;
let admin = null;
let token = "";
let messages = [];
let more = false;
let revision = 0;
let busy = false;
let sending = false;
let removing = false;
let replyingTo = null;
let deleteCursor = null;
let menuTrigger = null;
let menuMessage = null;
let composerFrame = 0;

function quoteMessage(message, prefix = "") {
  const quote = document.createElement("blockquote");
  quote.className = "message-quote";
  const name = document.createElement("strong");
  name.textContent = prefix ? prefix + " " + message.sender : message.sender;
  const text = document.createElement("p");
  if (message.deleted) {
    text.textContent = tr("Mensaje eliminado");
  } else {
    const chars = Array.from(message.body);
    text.textContent = chars.length > 160 ? chars.slice(0, 160).join("") + "…" : message.body;
  }
  quote.append(name, text);
  return quote;
}

function renderReply() {
  const message = messages.find(item => item.id === replyingTo && !item.deleted);
  if (!message) replyingTo = null;
  el("reply-preview").hidden = !message;
  el("reply-context").replaceChildren(...(message ? [quoteMessage(message, tr("Respondiendo a"))] : []));
}

function closeMessageMenu() {
  if (!menuTrigger) return;
  menuTrigger.setAttribute("aria-expanded", "false");
  el("message-menu").hidden = true;
  menuTrigger = menuMessage = null;
}

function viewportBounds() {
  const viewport = window.visualViewport;
  const left = viewport?.offsetLeft ?? 0;
  const top = viewport?.offsetTop ?? 0;
  return { left, top, right: left + (viewport?.width ?? innerWidth), bottom: top + (viewport?.height ?? innerHeight) };
}

function placeMessageMenu() {
  if (!menuTrigger) return;
  const anchor = menuTrigger.getBoundingClientRect();
  const viewport = viewportBounds();
  const history = el("history").getBoundingClientRect();
  if (anchor.bottom <= Math.max(history.top, viewport.top) || anchor.top >= Math.min(history.bottom, viewport.bottom)) {
    closeMessageMenu();
    return;
  }
  const menu = el("message-menu");
  const message = menuTrigger.closest("li").getBoundingClientRect();
  const width = menu.offsetWidth;
  const height = menu.offsetHeight;
  const below = message.bottom + 4;
  const above = message.top - height - 4;
  const bottom = viewport.bottom - height - 8;
  const top = below <= bottom ? below : above >= viewport.top + 8 ? above : Math.min(anchor.bottom + 4, bottom);
  menu.style.left = Math.max(viewport.left + 8, Math.min(anchor.right - width, viewport.right - width - 8)) + "px";
  menu.style.top = Math.max(viewport.top + 8, top) + "px";
}

function openMessageMenu(trigger, message) {
  const wasOpen = menuTrigger === trigger;
  closeMessageMenu();
  if (wasOpen) return;
  menuTrigger = trigger;
  menuMessage = message;
  trigger.setAttribute("aria-expanded", "true");
  el("delete-action").hidden = !message.can_delete;
  el("message-menu").hidden = false;
  placeMessageMenu();
  if (menuTrigger) el("reply-action").focus({ preventScroll: true });
}

function messageActions(message) {
  const trigger = document.createElement("button");
  trigger.type = "button";
  trigger.className = "message-trigger";
  trigger.textContent = "⋯";
  trigger.setAttribute("aria-label", tr("Acciones del mensaje"));
  trigger.setAttribute("aria-expanded", "false");
  trigger.setAttribute("aria-controls", "message-menu");
  trigger.addEventListener("click", () => openMessageMenu(trigger, message));
  return trigger;
}

function revealComposer() {
  const input = el("message");
  const viewport = window.visualViewport;
  if (viewport && viewport.scale !== 1) return;
  // Some mobile browsers shrink only the visual viewport for the keyboard.
  // Keep enough document space to scroll the controls clear of that edge.
  const inset = viewport ? Math.max(0, innerHeight - viewport.height) : 0;
  if (document.activeElement !== input || el("compose").hidden) {
    // A tap on Send can blur the text field before its click arrives.
    if (inset === 0) document.body.style.removeProperty("--keyboard-inset");
    return;
  }
  document.body.style.setProperty("--keyboard-inset", inset + "px");
  const area = viewportBounds();
  const row = input.parentElement.getBoundingClientRect();
  if (row.bottom > area.bottom - 12) {
    window.scrollBy({ top: row.bottom - area.bottom + 12, behavior: "instant" });
  } else if (row.top < area.top + 12) {
    window.scrollBy({ top: row.top - area.top - 12, behavior: "instant" });
  }
}

function scheduleComposerReveal() {
  cancelAnimationFrame(composerFrame);
  composerFrame = requestAnimationFrame(revealComposer);
}

function focusComposer() {
  el("message").focus({ preventScroll: true });
  scheduleComposerReveal();
}

function applyDeletions(ids) {
  if (ids.size === 0) return false;
  let changed = false;
  for (const message of messages) {
    if (ids.has(message.id) && !message.deleted) {
      message.body = "";
      message.deleted = true;
      message.can_delete = false;
      message.reply = null;
      changed = true;
    }
    if (message.reply && ids.has(message.reply.id) && !message.reply.deleted) {
      message.reply.body = "";
      message.reply.deleted = true;
      changed = true;
    }
  }
  return changed;
}

function render(scroll) {
  closeMessageMenu();
  const history = el("history");
  const offset = history.scrollHeight - history.scrollTop;
  const items = messages.map(message => {
    const item = document.createElement("li");
    item.classList.toggle("mine", message.admin === admin);
    item.classList.toggle("removed", Boolean(message.deleted));
    const head = document.createElement("div");
    head.className = "message-head";
    const info = document.createElement("span");
    info.className = "byline";
    info.textContent = message.sender + " · " + date.format(new Date(message.at));
    if (!message.deleted && message.admin === admin) {
      const receipt = document.createElement("span");
      receipt.className = "message-receipt";
      receipt.dataset.receipt = String(message.id);
      receipt.setAttribute("role", "img");
      info.append(" ", receipt);
    }
    head.append(info);
    if (!message.deleted) head.append(messageActions(message));
    item.append(head);
    if (message.reply) item.append(quoteMessage(message.reply));
    const body = document.createElement("p");
    body.textContent = message.deleted ? tr("Mensaje eliminado") : message.automatic ? tr(message.body) : message.body;
    item.append(body);
    return item;
  });
  el("messages").replaceChildren(...items);
  renderReceipts();
  el("older").hidden = !more;
  el("empty").hidden = items.length > 0;
  el("empty").textContent = tr(admin && !selected ? "Selecciona una conversación o un usuario." : "Todavía no hay mensajes.");
  renderReply();
  renderUnread();
  if (scroll === "bottom") history.scrollTop = history.scrollHeight;
  if (scroll === "preserve") history.scrollTop = history.scrollHeight - offset;
}

function renderReceipts() {
  for (const receipt of el("messages").querySelectorAll("[data-receipt]")) {
    const read = Number(receipt.dataset.receipt) <= recipientReadThrough;
    const label = tr(read ? "Leído" : "Enviado");
    receipt.textContent = read ? "✓✓" : "✓";
    receipt.classList.toggle("is-read", read);
    receipt.title = label;
    receipt.setAttribute("aria-label", label);
  }
}

function unreadLabel(count) {
  if (language === "en") return count === 1 ? "1 unread message" : count + " unread messages";
  return count === 1 ? "1 mensaje sin leer" : count + " mensajes sin leer";
}

function renderTitle() {
  el("title").textContent = selected ? tr("Usuario") + ": " + selected.username : tr("Administrador de Silo");
}

function renderAccounts(accounts) {
  if (!admin) return;
  const list = el("accounts");
  const key = JSON.stringify([language, selected?.id, accounts]);
  if (key === renderedAccounts) return;
  renderedAccounts = key;
  list.setAttribute("aria-label", tr("Conversaciones"));
  const active = list.contains(document.activeElement) ? document.activeElement.dataset.account : null;
  const ordered = [...accounts].sort((a, b) => Number(Boolean(b.unread)) - Number(Boolean(a.unread)));
  let focused;
  list.replaceChildren(...ordered.map(account => {
    const row = document.createElement("li");
    const button = document.createElement("button");
    button.type = "button";
    button.className = "account";
    button.dataset.account = account.id;
    if (account.id === selected?.id) button.setAttribute("aria-current", "true");
    const name = document.createElement("span");
    name.textContent = account.username;
    button.append(name);
    if (account.unread) {
      const badge = document.createElement("span");
      badge.className = "account-unread";
      badge.textContent = account.unread;
      badge.setAttribute("aria-hidden", "true");
      button.setAttribute("aria-label", account.username + ", " + unreadLabel(account.unread));
      button.append(badge);
    }
    if (account.id === active) focused = button;
    button.addEventListener("click", () => openChat(account));
    row.append(button);
    return row;
  }));
  focused?.focus({ preventScroll: true });
}

async function refresh(mode = "latest", autoRead = true) {
  const current = revision;
  const params = new URLSearchParams();
  if (selected) params.set("user", selected.id);
  if (mode === "older" && messages.length) params.set("before", messages[0].id);
  if (deleteCursor !== null) params.set("after_delete", deleteCursor);
  const data = await request("state?" + params);
  if (current !== revision) return;
  if (!data.reset_history && deleteCursor !== null && data.delete_cursor < deleteCursor) return;
  if (token && token !== data.token || admin !== null && admin !== data.admin) {
    location.reload();
    return;
  }
  admin = data.admin;
  el("library-notice").hidden = !data.library_paused;
  const siloPath = base.pathname.split("/api/v2/plugin-content/")[0];
  const back = el("back");
  back.href = siloPath + "/";
  back.hidden = false;
  token = data.token;
  el("panel").hidden = !admin;
  if (admin && directoryToken !== token) loadDirectory();
  el("compose").hidden = admin && !selected;
  accounts = data.accounts;
  unread = data.unread;
  chatUnread = data.chat_unread;
  const previousReadThrough = recipientReadThrough;
  recipientReadThrough = Math.max(recipientReadThrough, data.recipient_read_through ?? 0);
  if (viewer !== data.viewer) {
    viewer = data.viewer;
    try { language = localStorage.getItem(languageKey()) === "en" ? "en" : "es"; } catch {}
    renderLanguage();
  } else renderAccounts(accounts);
  const fresh = data.messages.reverse();
  deleteCursor = data.delete_cursor ?? null;
  const deleted = new Set(data.deleted_ids);
  for (const item of fresh) {
    if (item.deleted) deleted.add(item.id);
    if (item.reply?.deleted) deleted.add(item.reply.id);
  }
  let scroll = null;
  if (data.reset_history) {
    messages = fresh;
    more = data.more;
    scroll = "bottom";
  } else if (mode === "older") {
    messages = [...fresh, ...messages];
    more = data.more;
    scroll = "preserve";
  } else {
    const newest = messages.at(-1)?.id || 0;
    if (!messages.length || fresh.at(-1)?.id > newest) {
      const history = el("history");
      const atBottom = history.scrollHeight - history.scrollTop - history.clientHeight < 28;
      const extra = fresh.filter(message => message.id > newest);
      if (!messages.length || extra.length === 50) {
        messages = fresh;
        more = data.more;
      } else messages.push(...extra);
      scroll = mode === "open" || atBottom ? "bottom" : "";
    }
  }
  if (applyDeletions(deleted) || scroll !== null) render(scroll ?? "preserve");
  else if (recipientReadThrough !== previousReadThrough) renderReceipts();
  renderUnread();
  if (mode !== "latest" || status === "Vuelve a abrir Surichat desde tu sesión de Silo.") setStatus("");
  const activeMessages = el("messages").querySelectorAll("li:not(.removed)");
  const last = activeMessages[activeMessages.length - 1]?.getBoundingClientRect();
  const history = el("history").getBoundingClientRect();
  if (autoRead && mode !== "older" && chatUnread && !document.hidden && last &&
      last.bottom <= Math.min(history.bottom, document.documentElement.clientHeight) + 1 &&
      last.bottom > Math.max(history.top, 0)) {
    if (await markRead() && revision === current) await refresh("latest", false);
  }
}

function run(mode) {
  if (busy && mode !== "open") return Promise.resolve();
  const current = revision;
  busy = true;
  return refresh(mode).catch(error => {
    if (current !== revision) return;
    if (error.sessionExpired) {
      token = "";
      viewer = "";
      accounts = [];
      unread = chatUnread = 0;
      directoryStatus = "";
      directoryUsers = [];
      directoryToken = "";
      renderDirectory();
      selected = null;
      messages = [];
      recipientReadThrough = 0;
      replyingTo = deleteCursor = null;
      more = false;
      renderedAccounts = "";
      el("accounts").replaceChildren();
      el("results").replaceChildren();
      el("message").value = "";
      el("title").textContent = tr("Administrador de Silo");
      el("panel").hidden = true;
      el("back").hidden = true;
      el("compose").hidden = true;
      render("bottom");
    }
    setStatus(error.message);
  }).finally(() => {
    if (current === revision) busy = false;
  });
}

function openChat(account) {
  revision++;
  selected = account;
  messages = [];
  recipientReadThrough = 0;
  replyingTo = deleteCursor = null;
  more = false;
  chatUnread = 0;
  renderTitle();
  renderAccounts(accounts);
  el("message").value = "";
  el("compose").hidden = admin && !selected;
  render("bottom");
  el("title").focus({ preventScroll: true });
  if (matchMedia("(max-width: 730px)").matches) {
    el("title").closest(".chat").scrollIntoView({ block: "start" });
  }
  run("open");
}

function renderDirectory() {
  const select = el("directory");
  const placeholder = directoryUsers.length ? "Selecciona un usuario" : directoryStatus || "Cargando usuarios…";
  const ordered = [...directoryUsers].sort((a, b) => a.username.localeCompare(b.username, language));
  select.replaceChildren(new Option(tr(placeholder), ""), ...ordered.map(user => new Option(user.username, user.id)));
  select.disabled = !directoryUsers.length;
  el("results").textContent = tr(directoryStatus);
  el("retry-directory").hidden = !directoryStatus || directoryStatus === "No hay usuarios activos.";
}

async function loadDirectory() {
  const current = token;
  directoryToken = current;
  directoryStatus = "";
  renderDirectory();
  try {
    const users = new Map();
    const cursors = new Set();
    let cursor = "";
    do {
      const data = await request("directory?" + new URLSearchParams({ cursor }));
      if (token !== current) return;
      for (const user of data.items) users.set(user.id, user);
      cursor = data.next_cursor || "";
      if (cursor && (cursors.has(cursor) || cursors.size >= 1000)) throw new Error("No se pudo consultar las cuentas del servidor.");
      cursors.add(cursor);
    } while (cursor);
    directoryUsers = [...users.values()];
    if (!directoryUsers.length) directoryStatus = "No hay usuarios activos.";
  } catch (error) {
    if (token !== current) return;
    directoryStatus = error.message;
  }
  renderDirectory();
}

el("directory").addEventListener("change", event => {
  const account = directoryUsers.find(user => user.id === event.currentTarget.value);
  event.currentTarget.value = "";
  if (account) openChat(account);
});
el("retry-directory").addEventListener("click", loadDirectory);

el("reply-action").addEventListener("click", () => {
  if (!menuMessage) return;
  replyingTo = menuMessage.id;
  closeMessageMenu();
  renderReply();
  focusComposer();
});

el("delete-action").addEventListener("click", () => {
  if (!menuMessage?.can_delete) return;
  const id = menuMessage.id;
  const trigger = menuTrigger;
  closeMessageMenu();
  trigger.focus({ preventScroll: true });
  deleteMessage(id);
});

document.addEventListener("pointerdown", event => {
  if (menuTrigger && !menuTrigger.contains(event.target) && !el("message-menu").contains(event.target)) closeMessageMenu();
});
document.addEventListener("focusin", event => {
  if (menuTrigger && !menuTrigger.contains(event.target) && !el("message-menu").contains(event.target)) closeMessageMenu();
});
document.addEventListener("keydown", event => {
  if (event.key !== "Escape" || !menuTrigger) return;
  const trigger = menuTrigger;
  closeMessageMenu();
  trigger.focus({ preventScroll: true });
  event.preventDefault();
});
document.addEventListener("scroll", placeMessageMenu, true);

function viewportResized() {
  placeMessageMenu();
  scheduleComposerReveal();
}
window.addEventListener("resize", viewportResized);
window.visualViewport?.addEventListener("resize", viewportResized);
el("message").addEventListener("focus", scheduleComposerReveal);
el("message").addEventListener("blur", scheduleComposerReveal);

el("cancel-reply").addEventListener("click", () => {
  replyingTo = null;
  renderReply();
  focusComposer();
});

async function deleteMessage(id) {
  if (removing || sending || !token || !confirm(tr("¿Eliminar este mensaje para los dos?"))) return;
  const current = revision;
  removing = true;
  try {
    await request("delete", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id, user: selected?.id || "", token }),
    });
    if (current === revision) {
      revision++;
      applyDeletions(new Set([id]));
      render("preserve");
      await run("open");
    }
  } catch (error) {
    if (current === revision) setStatus(error.message);
  } finally {
    removing = false;
  }
}

el("message").addEventListener("keydown", event => {
  if (event.key !== "Enter" || event.shiftKey || event.isComposing || event.keyCode === 229) return;
  event.preventDefault();
  if (!event.repeat && event.currentTarget.value.trim()) el("compose").requestSubmit();
});

el("compose").addEventListener("submit", async event => {
  event.preventDefault();
  if (sending || removing || !token || admin && !selected) return;
  sending = el("send").disabled = true;
  const input = el("message");
  const body = input.value;
  const replyTo = replyingTo;
  const current = revision;
  try {
    await request("send", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ body, user: selected?.id || "", token, reply_to: replyTo }),
    });
    if (current === revision) {
      if (input.value === body) input.value = "";
      if (replyingTo === replyTo) replyingTo = null;
      renderReply();
      await run("open");
      el("history").scrollTop = el("history").scrollHeight;
    }
  } catch (error) {
    if (current === revision) setStatus(error.message);
  } finally {
    sending = el("send").disabled = false;
  }
});
el("older").addEventListener("click", () => run("older"));
el("language").addEventListener("change", event => {
  language = event.currentTarget.value;
  try { if (viewer) localStorage.setItem(languageKey(), language); } catch {}
  renderLanguage();
});
async function markRead() {
  const through = messages.findLast(message => !message.deleted)?.id;
  if (marking || !through || !token) return;
  const current = revision;
  marking = el("read").disabled = true;
  try {
    await request("read", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ user: selected?.id || "", through, token }),
    });
    return true;
  } catch (error) {
    if (revision === current) setStatus(error.message);
    return false;
  } finally {
    marking = el("read").disabled = false;
  }
}
el("read").addEventListener("click", async () => {
  const current = revision;
  if (await markRead() && revision === current) await run("latest");
});
document.addEventListener("visibilitychange", () => {
  if (!document.hidden && !marking) run("latest");
});

const playbackDialog = el("playback-dialog");
const playbackForm = el("playback-form");
const playbackMessage = el("playback-message");
const playbackTargets = el("playback-targets");
let playbackLoading = false;
let playbackSending = false;
let playbackSent = false;
let playbackSessions = [];

function selectedPlaybackSessions() {
  return playbackSessions.filter(session => session.checkbox.checked);
}

function renderPlaybackControls() {
  const selected = selectedPlaybackSessions();
  const users = new Set(selected.map(session => session.user_id || session.username || session.session_id)).size;
  el("playback-count").textContent = language === "en"
    ? `${users} selected users · ${selected.length} sessions`
    : `${users} usuarios seleccionados · ${selected.length} sesiones`;
  const busy = playbackLoading || playbackSending;
  el("refresh-playback-sessions").disabled = busy;
  el("send-playback-notice").disabled = busy || playbackSent || !selected.length || !playbackMessage.value.trim();
  el("close-playback-notice").disabled = busy;
  playbackMessage.readOnly = playbackSending || playbackSent;
}

async function fetchPlaybackSessions() {
  let cursor = "";
  const cursors = new Set();
  const sessions = new Map();
  do {
    const page = await request("playback-sessions?" + new URLSearchParams({ cursor }));
    for (const session of page.items) sessions.set(session.session_id, session);
    cursor = page.next_cursor || "";
    if (cursor && (cursors.has(cursor) || cursors.size >= 100)) {
      throw new Error("No se pudo consultar la reproducción en Silo.");
    }
    cursors.add(cursor);
  } while (cursor);
  return sessions;
}

async function loadPlaybackSessions() {
  if (playbackLoading || playbackSending) return;
  playbackLoading = true;
  if (playbackSent) playbackMessage.value = "";
  playbackSent = false;
  playbackSessions = [];
  playbackTargets.replaceChildren();
  el("playback-status").textContent = tr("Consultando sesiones…");
  renderPlaybackControls();
  try {
    const sessions = await fetchPlaybackSessions();
    for (const session of sessions.values()) {
      const row = document.createElement("li");
      row.className = "playback-target";
      const label = document.createElement("label");
      const checkbox = document.createElement("input");
      checkbox.type = "checkbox";
      checkbox.checked = true;
      checkbox.addEventListener("change", renderPlaybackControls);
      const details = document.createElement("span");
      const name = document.createElement("strong");
      name.textContent = [session.username || tr("Usuario de Silo"), session.profile_name].filter(Boolean).join(" · ");
      details.append(name, [session.device, session.media_title].filter(Boolean).join(" · "));
      label.append(checkbox, details);
      row.append(label);
      playbackTargets.append(row);
      playbackSessions.push({ ...session, checkbox });
    }
    el("playback-status").textContent = sessions.size ? "" : tr("No hay sesiones en reproducción que admitan avisos.");
  } catch (error) {
    el("playback-status").textContent = tr(error.message);
  } finally {
    playbackLoading = false;
    renderPlaybackControls();
  }
}

el("open-playback-notice").addEventListener("click", () => {
  if (!admin || playbackDialog.open) return;
  playbackDialog.showModal();
  void loadPlaybackSessions();
});
el("close-playback-notice").addEventListener("click", () => playbackDialog.close());
playbackDialog.addEventListener("cancel", event => {
  if (playbackSending || playbackLoading) event.preventDefault();
});
el("refresh-playback-sessions").addEventListener("click", loadPlaybackSessions);
playbackMessage.addEventListener("input", renderPlaybackControls);
playbackForm.addEventListener("submit", async event => {
  event.preventDefault();
  if (!admin || playbackLoading || playbackSending || playbackSent) return;
  const targets = selectedPlaybackSessions();
  const message = playbackMessage.value.trim();
  if (!targets.length || !message) return;
  playbackSending = true;
  for (const session of playbackSessions) session.checkbox.disabled = true;
  renderPlaybackControls();
  const counts = { acknowledged: 0, dispatched: 0, unavailable: 0, failed: 0, unknown: 0 };
  const status = el("playback-status");
  status.textContent = tr("Consultando sesiones…");
  let currentSessions;
  try {
    currentSessions = await fetchPlaybackSessions();
  } catch (error) {
    status.textContent = tr(error.message);
    playbackSending = false;
    for (const session of playbackSessions) session.checkbox.disabled = false;
    renderPlaybackControls();
    return;
  }
  const currentTargets = targets.map(target => currentSessions.get(target.session_id)).filter(Boolean);
  counts.unavailable = targets.length - currentTargets.length;
  status.textContent = language === "en" ? "Sending notices…" : "Enviando avisos…";
  const pending = currentTargets.values();
  async function sendNotices() {
    for (const session of pending) {
      const { session_id, command_id, sequence, signature } = session;
      try {
        const { result } = await request("playback-notice", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ token, message, target: { session_id, command_id, sequence, signature } }),
        });
        counts[Object.hasOwn(counts, result) ? result : "unknown"]++;
      } catch {
        counts.unknown++;
      }
    }
  }
  await Promise.all(Array.from({ length: Math.min(3, currentTargets.length) }, sendNotices));
  playbackSending = false;
  playbackSent = true;
  renderPlaybackControls();
  status.textContent = language === "en"
    ? `Confirmed ${counts.acknowledged} · Unconfirmed ${counts.dispatched} · Unavailable ${counts.unavailable} · Failed ${counts.failed} · Unknown ${counts.unknown}`
    : `Confirmados ${counts.acknowledged} · Sin confirmación ${counts.dispatched} · No disponibles ${counts.unavailable} · Fallidos ${counts.failed} · Resultado incierto ${counts.unknown}`;
});

renderLanguage();
run("open");
setInterval(() => { if (!document.hidden && !sending && !removing && !marking) run("latest"); }, 5000);
