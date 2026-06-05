/**
 * LinkVault Incremental & Paginated Backup Script
 * Fetches modified links from LinkVault and updates Google Sheets & Drive.
 * 
 * SETUP INSTRUCTIONS:
 * Set the following in Script Properties (Settings -> Script Properties):
 * 1. API_URL      : [Your URL]/api/backup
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
        link.updated_at ? formatDate(link.updated_at) : "",
        link.notes || ""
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

// Helper to find or create parent backup folder
function getOrCreateFolder(name) {
  const folders = DriveApp.getFoldersByName(name);
  if (folders.hasNext()) {
    return folders.next();
  }
  return DriveApp.createFolder(name);
}

// Helper to open or create Spreadsheet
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
    const headers = ["Link ID", "Title", "URL", "Description", "Tags", "Star", "Saved Date", "Last Modified", "Notes"];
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

// Build map of existing Link IDs -> Sheet Row numbers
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

// Log raw delta run JSON file in "raw_archives" subdirectory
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

// Helper to format ISO timestamps to localized human-readable dates
function formatDate(isoString) {
  if (!isoString) return "";
  try {
    const d = new Date(isoString);
    return Utilities.formatDate(d, Session.getScriptTimeZone(), "yyyy-MM-dd HH:mm:ss");
  } catch (e) {
    return isoString;
  }
}
