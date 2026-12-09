<p align="center">
  <img src="internal/review/web/logo.png" alt="Duplicata" width="240">
</p>

<h1 align="center">Duplicata Versions</h1>

<p align="center">Review movie and episode versions in your Silo libraries.</p>

## Install

Add the Suricata catalog in Silo to install the plugin and receive updates:

```text
https://raw.githubusercontent.com/deejayexe/silo-plugin-suricata/main/manifest.json
```

For manual installation, download the Linux binary for your architecture from [Releases](https://github.com/deejayexe/silo-plugin-suricata/releases).

## Setup

1. Save a dedicated administrator API key configured in Silo for **100 requests/s, 6000/min and burst 100**.
2. Leave the server URL and profile blank to use Silo's internal address and the account's primary profile.
3. Use **Catalog** to search across the libraries available to that profile, or use **Analysis** to scan a selected library for duplicates.

## Find versions

Open **Catalog**, choose **Movies** or **Series**, and search by title. Use the poster and year to identify the right title. For a series, choose a season and episode. The version list shows each file's library, resolution, codecs, size and edition.

## Delete files

Deletion is disabled by default. To enable it, configure **Authorized folders** using real, absolute paths inside the Silo container, enable **File deletion** and allow write access to the media mount.

Choose **Review deletion** and check the file to remove. When several versions are listed, check the copy to retain, then confirm with **Delete file**. In **Catalog**, the retained copy can be in another library. If Silo lists only one version for the selected movie or episode, read the warning and confirm with **Delete only version**. In **Analysis**, start with a complete library scan and retain a verified copy.

Deletion is permanent. The plugin rechecks the selected file and any retained copy on confirmation. Multipart files and files spanning multiple episodes are protected. Silo reflects the change after its next library scan. Released space is an estimate because hardlinks can retain the data.

## History

**Save to history** saves results without deleting media. **Continue review** reopens a saved analysis without rescanning; only complete analyses allow deletion. History is kept in memory and clears when Silo or the plugin process restarts.

Linux amd64 and arm64 · Administrator access · [MIT License](LICENSE)
