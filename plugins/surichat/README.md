<p align="center">
  <img src="brand/surichat.png" alt="Surichat" width="240">
</p>

<h1 align="center">Surichat</h1>

<p align="center">Private support chat for Silo users and administrators.</p>

## Install

In Silo Web, open **Administration → Plugins → Repositories** and add the Suricata catalog:

```text
https://raw.githubusercontent.com/deejayexe/silo-plugin-suricata/main/manifest.json
```

Refresh the catalog and install **Surichat**. For manual installation, download the Surichat binary for your Linux architecture from [Releases](https://github.com/deejayexe/silo-plugin-suricata/releases).

## Setup

1. In **Surichat settings**, set **Absolute SQLite path** to a writable, persistent path inside your Silo server or container. The default is `/config/silo/surichat/chat.sqlite`. The plugin creates the database when first opened. Back up this file to keep a copy of your chat history.
2. To let administrators start a conversation and look up notification recipients, set **Internal Silo URL** and save a dedicated **Administrator API key** with the `admin:monitor:read` scope. Use the server base URL, for example `http://127.0.0.1:8080` with the standard Silo Docker setup.

## Use Surichat

Open **Surichat** from the Silo Web user menu. Users can write to their Silo administrator. Administrators see unread counts by conversation and can start a chat from the list of enabled user accounts.

Surichat marks new messages as read when the latest message is visible. Press **Enter** to send or **Shift+Enter** to add a line break.

One check means Surichat saved the message. Two checks mark it as read by the recipient in the chat.

Open a message's **⋯** menu and select **Reply** to quote it. Select **Delete** on a message you sent to remove its text for both sides of the conversation. The history shows **Message deleted** where the original message appeared.

## Optional playback notices

1. Keep the existing read key with `admin:monitor:read` and the internal Silo URL. Under **Playback notices (optional)**, enter a separate administrator key with `admin:sessions:control`.
2. In the Surichat administrator panel, open **Notify active players**, select the sessions and send your notice. Paused sessions and players without native playback control are excluded.

The player controls how long it displays the notice. The results distinguish player acknowledgement, unconfirmed dispatch, unavailable sessions and failures.

## Email reminders

Enable **Email reminders** and enter your SMTP settings, a support mailbox address, and the public Silo URL. Surichat sends alerts about user messages to the support mailbox and alerts about replies to the user's Silo email address, when available.

The first reminder defaults to **10 minutes** after an unread message and the second to **4 hours** after the first attempt. Both delays can be changed in the settings. The scheduled task checks for due reminders every **5 minutes** by default. A saved Silo schedule takes precedence. Each message can generate up to two attempts. Reading a message stops pending reminders. For the shared support mailbox, a reading confirmation by any administrator stops reminders for that message.

Reminders use the server's public branding and include a sign-in link when a public URL is set. Chat messages remain in the SQLite database.

## Optional Gotify notifications

1. Create a **Surichat** application in Gotify and copy its application token.
2. In the Surichat plugin settings, open **Gotify notifications (optional)**, enable it and enter your Gotify server URL and application token. Surichat accepts legacy and enhanced `gtfya` application tokens.
3. Choose **Español** or **English** for the notification title and date format. Gotify timestamps use the Silo server's local time.

When a user writes to the administrator, Gotify receives the user's Silo name, the full message and its original chat timestamp. Messages from the same user within five seconds can appear together. Open the conversation in Surichat to mark it as read and stop its pending email reminders.

Enable **Notify when users read replies** to receive a separate Gotify notice when a user reads new administrator replies. A notice includes the user's name and the number of replies read.

Linux amd64 and arm64 · English and Spanish · [MIT License](LICENSE)
